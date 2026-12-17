package postgres

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain"
	d "go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// CodingAdmissions uses the same command ledger, author lock, slot limit and
// transactional outbox as Quiz. Only the frozen draft lookup differs.
type CodingAdmissions struct {
	primary *sql.DB
	unit    *ReviewUnitOfWork
	writer  *ReviewPublicationWriter
}

var _ community.CodingAdmissions = (*CodingAdmissions)(nil)

func NewCodingAdmissions(db *sql.DB) (*CodingAdmissions, error) {
	u, err := NewReviewUnitOfWork(db)
	if err != nil {
		return nil, err
	}
	w, err := NewReviewPublicationWriter(db)
	if err != nil {
		return nil, err
	}
	return &CodingAdmissions{db, u, w}, nil
}

func codingAdmissionCommand(author string, in community.CodingSubmissionInput) (d.Command, error) {
	if !quizUUID(in.RequestID) || !quizUUID(in.AdmissionID) || !quizUUID(in.ReviewID) {
		return d.Command{}, d.ErrInvalid
	}
	return admissionCommand(author, in.ContentID, in.CommandID, in.RevisionID, in)
}

func (s *CodingAdmissions) Find(ctx context.Context, author string, in community.CodingSubmissionInput) (d.Outcome, bool, error) {
	cmd, err := codingAdmissionCommand(author, in)
	if err != nil {
		return d.Outcome{}, false, err
	}
	ctx, cancel := context.WithTimeout(ctx, reviewUnitBudget)
	defer cancel()
	return s.unit.findAdmission(ctx, cmd, in.ReviewID)
}

type codingDraft struct {
	primary *sql.DB
	author  string
	in      community.CodingSubmissionInput
}

func (s *CodingAdmissions) DraftLookup(author string, in community.CodingSubmissionInput) community.ReviewLookup {
	return codingDraft{s.primary, author, in}
}
func (l codingDraft) Get(ctx context.Context, id string) (community.Review, error) {
	if _, err := codingAdmissionCommand(l.author, l.in); err != nil || id != l.in.ReviewID {
		return community.Review{}, d.ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, reviewUnitBudget)
	defer cancel()
	return l.draft(ctx, l.primary, l.author, false)
}

const codingDraftSQL = `SELECT p.id::text,c.author_id::text,c.track,c.id::text,r.id::text,ds.id::text,sol.id::text,
 coalesce(pr.metadata->>'reference_attempt_id',''),coalesce(pr.metadata->>'dataset_version',''),
 ds.checksum,ds.test_count,sol.source_sha256
 FROM public.review_contents c
 JOIN public.problems p ON p.id=c.problem_id AND p.author_id=c.author_id::text AND p.track=c.track
 JOIN public.content_revisions r ON r.content_id=c.id AND r.id=c.draft_revision_id AND r.kind='problem'
 JOIN public.problem_review_revisions pr ON pr.revision_id=r.id AND pr.content_id=c.id AND pr.problem_id=p.id
 JOIN public.problem_testcase_revisions ds ON ds.id=pr.dataset_id AND ds.problem_id=p.id
 JOIN public.reference_solution_revisions sol ON sol.id=pr.reference_solution_revision_id AND sol.content_id=c.id AND sol.problem_id=p.id
 JOIN public.test_cases tc ON tc.problem_id=p.id
 WHERE ` + codingSnapshot + ` AND c.public_revision_id IS NULL AND c.author_id=$1 AND c.kind='problem' AND c.id=$2 AND r.id=$3 AND p.deleted_at IS NULL AND p.is_hidden
 AND c.track IN ('dsa','beyond-leetcode') AND encode(sha256(convert_to(sol.source,'UTF8')),'hex')=sol.source_sha256
 AND NOT EXISTS(SELECT 1 FROM public.content_reviews live WHERE live.content_id=c.id AND live.state IN ('precheck','pending','claimed'))`

func (l codingDraft) draft(ctx context.Context, db admissionReader, author string, locked bool) (community.Review, error) {
	query := codingDraftSQL
	if locked {
		query += " FOR SHARE OF p,tc NOWAIT"
	}
	var current community.Review
	var attempt d.ReferenceAttempt
	var version string
	b := &current.Binding
	b.Kind, b.ReviewID = d.Problem, l.in.ReviewID
	err := db.QueryRowContext(ctx, query, author, l.in.ContentID, l.in.RevisionID).Scan(&current.Subject, &current.AuthorID, &current.Track, &b.ContentID, &b.RevisionID, &b.DatasetID, &b.ReferenceSolutionRevisionID,
		&attempt.AttemptID, &version, &attempt.DatasetSHA256, &attempt.TestCount, &attempt.SourceSHA256)
	if errors.Is(err, sql.ErrNoRows) {
		return community.Review{}, d.ErrConflict
	}
	if err != nil {
		return community.Review{}, reviewUnitError(ctx, err)
	}
	v, err := strconv.ParseInt(version, 10, 32)
	attempt.Binding = *b
	attempt.DatasetVersion = int(v)
	if err != nil || strconv.FormatInt(v, 10) != version || attempt.Validate() != nil {
		return community.Review{}, d.ErrConflict
	}
	return current, ctx.Err()
}

func (s *CodingAdmissions) Admit(ctx context.Context, actor community.Actor, in community.CodingSubmissionInput, e community.AdmissionEvidence) (d.Outcome, error) {
	if actor.Role.Level() == 0 {
		return d.Outcome{}, domain.ErrActorUnauthenticated
	}
	cmd, err := codingAdmissionCommand(actor.ID, in)
	if err != nil {
		return d.Outcome{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, reviewUnitBudget)
	defer cancel()
	lookup := codingDraft{s.primary, actor.ID, in}
	return s.unit.admit(ctx, s.writer, actor, cmd, admissionIDs{in.CommandID, in.RequestID, in.AdmissionID, in.ReviewID, in.RevisionID}, e, lookup.draft)
}
