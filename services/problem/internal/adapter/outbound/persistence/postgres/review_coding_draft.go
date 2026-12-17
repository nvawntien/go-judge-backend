package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/google/uuid"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/problem/internal/application/usecase/community"
	d "go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

var _ community.CodingDrafts = (*CodingAdmissions)(nil)

func (s *CodingAdmissions) ResolveDraft(ctx context.Context, author string, problem int64) (string, error) {
	var content string
	err := s.primary.QueryRowContext(ctx, `SELECT id::text FROM public.review_contents WHERE kind='problem' AND problem_id=$1 AND author_id=$2`, problem, author).Scan(&content)
	if errors.Is(err, sql.ErrNoRows) {
		return "", d.ErrConflict
	}
	if err != nil {
		return "", reviewUnitError(ctx, err)
	}
	return content, nil
}

const previewSQL = `SELECT c.track,tc.zip_object_key,tc.version,tc.test_count,
 encode(sha256(convert_to(jsonb_build_array(p.description,` + codingPublicFields + `)::text,'UTF8')),'hex')
 FROM public.review_contents c
 JOIN public.problems p ON p.id=c.problem_id AND p.author_id=c.author_id::text AND p.track=c.track
 JOIN public.test_cases tc ON tc.problem_id=p.id
 WHERE c.id=$1 AND c.author_id=$2 AND p.id=$3 AND p.is_hidden AND p.deleted_at IS NULL AND c.public_revision_id IS NULL
 AND EXISTS(SELECT FROM public.problem_tags pt JOIN public.tags t ON t.id=pt.tag_id
 WHERE pt.problem_id=p.id AND t.is_active AND t.deleted_at IS NULL AND t.slug LIKE 'company-%')
 AND NOT EXISTS(SELECT FROM public.problem_contest_reservation_claims WHERE problem_id=p.id)
 AND NOT EXISTS(SELECT FROM public.content_reviews r LEFT JOIN public.review_decisions v ON v.review_id=r.id
 WHERE r.id=c.current_review_id AND NOT (r.state='precheck_failed' OR r.state='decided' AND v.decision_type='changes_requested'))`

func (s *CodingAdmissions) Preview(ctx context.Context, c community.Candidate) (community.Candidate, error) {
	return readCandidate(ctx, s.primary, c, false)
}
func readCandidate(ctx context.Context, q admissionReader, c community.Candidate, lock bool) (community.Candidate, error) {
	query := previewSQL
	if schema.ProblemRuntimeVersion() >= 15 {
		query += " AND p.judge_mode = ''"
	}
	if lock {
		query += " FOR UPDATE OF p NOWAIT FOR SHARE OF tc NOWAIT"
	}
	err := q.QueryRowContext(ctx, query, c.Submission.ContentID, c.Review.AuthorID, c.Request.ProblemID).Scan(&c.Review.Track, &c.ObjectKey, &c.Version, &c.Count, &c.SnapshotSHA256)
	if errors.Is(err, sql.ErrNoRows) {
		return c, d.ErrConflict
	}
	if err != nil {
		return c, reviewUnitError(ctx, err)
	}
	c.Review.Subject = strconv.FormatInt(c.Request.ProblemID, 10)
	c.Review.Binding.DatasetID = uuid.NewSHA1(uuid.NameSpaceOID, []byte("coding-dataset:"+c.Review.Subject+":"+c.ObjectKey)).String()
	return c, nil
}

func (s *CodingAdmissions) Freeze(ctx context.Context, actor community.Actor, c community.Candidate, e community.AdmissionEvidence) (d.Outcome, error) {
	in := c.Submission
	cmd, err := codingAdmissionCommand(actor.ID, in)
	if err != nil {
		return d.Outcome{}, err
	}
	if actor.ID != c.Review.AuthorID || in.ReviewID != c.Review.Binding.ReviewID || in.ContentID != c.Review.Binding.ContentID || in.RevisionID != c.Review.Binding.RevisionID {
		return d.Outcome{}, d.ErrConflict
	}
	return s.unit.admit(ctx, s.writer, actor, cmd, admissionIDs{in.CommandID, in.RequestID, in.AdmissionID, in.ReviewID, in.RevisionID}, e,
		func(ctx context.Context, _ admissionReader, author string, locked bool) (community.Review, error) {
			tx, err := owningReviewSQLTx(ctx)
			if err != nil || !locked {
				return community.Review{}, d.ErrUnavailable
			}
			checked, err := readCandidate(ctx, tx, c, true)
			if err != nil {
				return community.Review{}, err
			}
			if checked != c {
				return community.Review{}, d.ErrConflict
			}
			if err = freezeRevision(ctx, tx, c); err != nil {
				return community.Review{}, err
			}
			lookup := codingDraft{s.primary, author, in}
			return lookup.draft(ctx, tx, author, true)
		})
}

func freezeRevision(ctx context.Context, tx *sql.Tx, c community.Candidate) error {
	b := c.Review.Binding
	id := c.Request.ProblemID
	_, err := tx.ExecContext(ctx, `INSERT INTO public.content_revisions(id,content_id,kind,revision_number)
 SELECT $1,$2,'problem',coalesce(max(revision_number),0)+1 FROM public.content_revisions WHERE content_id=$2`, b.RevisionID, b.ContentID)
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO public.problem_testcase_revisions(id,problem_id,object_key,checksum,test_count,policy_version)
 VALUES($1,$2,$3,$4,$5,'reference-v1') ON CONFLICT(id) DO NOTHING`, b.DatasetID, id, c.ObjectKey, c.DatasetSHA256, c.Count)
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO public.reference_solution_revisions(id,content_id,problem_id,language,source,source_sha256,policy_version)
 VALUES($1,$2,$3,$4,$5,encode(sha256(convert_to($5,'UTF8')),'hex'),'reference-v1')`, b.ReferenceSolutionRevisionID, b.ContentID, id, c.Request.Language, c.Request.Source)
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO public.problem_review_revisions(revision_id,content_id,problem_id,statement,metadata,dataset_id,reference_solution_revision_id)
 SELECT $1,$2,p.id,p.description,jsonb_build_object('reference_attempt_id',$3::text,'dataset_version',$4::int,'publication',`+codingPublicFields+`),ds.id,$5
 FROM public.problems p JOIN public.problem_testcase_revisions ds ON ds.problem_id=p.id
 WHERE p.id=$6 AND ds.id=$7 AND ds.checksum=$8 AND ds.object_key=$9 AND ds.test_count=$10
 AND encode(sha256(convert_to(jsonb_build_array(p.description,`+codingPublicFields+`)::text,'UTF8')),'hex')=$11`,
		b.RevisionID, b.ContentID, c.AttemptID, c.Version, b.ReferenceSolutionRevisionID, id, b.DatasetID, c.DatasetSHA256, c.ObjectKey, c.Count, c.SnapshotSHA256)
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return d.ErrConflict
	}
	_, err = tx.ExecContext(ctx, "UPDATE public.review_contents SET draft_revision_id=$2 WHERE id=$1", b.ContentID, b.RevisionID)
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	return nil
}
