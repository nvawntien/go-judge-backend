package postgres

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"

	producer "go-judge-system/services/problem/internal/adapter/outbound/outbox"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase/community"
	d "go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type CodingCompletions struct {
	unit   *ReviewUnitOfWork
	writer *ReviewPublicationWriter
}

var _ community.CodingCompletionStore = (*CodingCompletions)(nil)

func NewCodingCompletions(db *sql.DB) (*CodingCompletions, error) {
	u, err := NewReviewUnitOfWork(db)
	if err != nil {
		return nil, err
	}
	w, err := NewReviewPublicationWriter(db)
	if err != nil {
		return nil, err
	}
	return &CodingCompletions{u, w}, nil
}

func codingCommand(in community.CodingCheck) (d.Command, error) {
	b := in.Attempt.Binding
	raw, err := json.Marshal(in)
	if err != nil || in.Attempt.Validate() != nil || !quizUUID(in.PrecheckID) {
		return d.Command{}, d.ErrInvalid
	}
	digest := sha256.Sum256(raw)
	cmd := d.Command{ID: in.CommandID, AuthorID: in.AuthorID, ActorID: in.AuthorID, ContentID: b.ContentID, RevisionID: b.RevisionID, Purpose: "complete-precheck", PayloadSHA256: hex.EncodeToString(digest[:])}
	return cmd, cmd.Validate()
}

func (s *CodingCompletions) FindCodingCompletion(ctx context.Context, in community.CodingCheck) (d.Outcome, bool, error) {
	cmd, err := codingCommand(in)
	if err != nil {
		return d.Outcome{}, false, err
	}
	ctx, cancel := context.WithTimeout(ctx, reviewUnitBudget)
	defer cancel()
	out, err := readReviewCommand(ctx, s.unit.primary, cmd)
	if errors.Is(err, sql.ErrNoRows) {
		return d.Outcome{}, false, nil
	}
	if err != nil {
		return d.Outcome{}, false, reviewUnitError(ctx, err)
	}
	return out, true, nil
}

const codingPrecheckSQL = `SELECT p.id::text,j.origin,coalesce(j.originating_request_id,'')
 FROM public.review_contents c
 JOIN public.problems p ON p.id=c.problem_id AND p.author_id=c.author_id::text AND p.track=c.track
 JOIN public.content_reviews r ON r.id=c.current_review_id AND r.author_id=c.author_id AND r.content_id=c.id AND r.revision_id=c.draft_revision_id
 JOIN public.problem_review_revisions pr ON pr.revision_id=r.revision_id AND pr.problem_id=p.id AND pr.content_id=c.id
 JOIN public.problem_testcase_revisions ds ON ds.id=r.dataset_id AND ds.id=pr.dataset_id AND ds.problem_id=p.id
 JOIN public.reference_solution_revisions sol ON sol.id=r.reference_solution_revision_id AND sol.id=pr.reference_solution_revision_id AND sol.content_id=c.id AND sol.problem_id=p.id
 JOIN public.review_admissions a ON a.id=r.admission_id AND a.review_id=r.id AND a.author_id=c.author_id
  AND a.content_id=c.id AND a.revision_id=r.revision_id AND a.observed_at<=r.submitted_at AND r.submitted_at<a.valid_until
 JOIN public.review_reservations held ON held.review_id=r.id AND held.author_id=c.author_id
 JOIN public.review_publication_facts j ON j.review_id=r.id AND j.content_id=c.id AND j.full_type=$12
 WHERE c.id=$1 AND c.author_id=$2 AND c.kind='problem' AND r.kind='problem' AND r.state='precheck'
 AND r.id=$3 AND r.revision_id=$4 AND ds.id=$5 AND sol.id=$6 AND ds.checksum=$7 AND ds.test_count=$8
 AND sol.source_sha256=$9 AND encode(sha256(convert_to(sol.source,'UTF8')),'hex')=sol.source_sha256
 AND pr.metadata->>'reference_attempt_id'=$10 AND pr.metadata->>'dataset_version'=$11::int::text
 AND EXISTS (SELECT FROM public.review_reference_dispatches j
  JOIN public.review_reference_claims k USING(attempt_id)
  WHERE j.review_id=r.id AND j.attempt_id::text=$10 AND j.deadline>clock_timestamp())
 AND p.deleted_at IS NULL AND p.is_hidden FOR UPDATE OF r,p NOWAIT`

func (s *CodingCompletions) CommitCodingCompletion(ctx context.Context, in community.CodingCheck, evidence community.CodingPrecheckEvidence) (d.Outcome, error) {
	e := evidence.Receipt()
	cmd, err := codingCommand(in)
	if err != nil || in.Attempt != e.Attempt || d.Transition(d.Precheck, e.Target) != nil || (e.Target != d.Pending && e.Target != d.PrecheckFailed) {
		return d.Outcome{}, d.ErrInvalid
	}
	return s.unit.Execute(ctx, cmd, func(ctx context.Context, _ outbound.ReviewTransaction) (d.Outcome, error) {
		tx, err := owningReviewSQLTx(ctx)
		if err != nil {
			return d.Outcome{}, err
		}
		if err = writeCodingCompletion(ctx, tx, s.writer, in, e); err != nil {
			return d.Outcome{}, err
		}
		return d.Outcome{ID: in.PrecheckID}, nil
	})
}

func writeCodingCompletion(ctx context.Context, tx *sql.Tx, w *ReviewPublicationWriter, in community.CodingCheck, e community.CodingReceipt) error {
	a, b := in.Attempt, in.Attempt.Binding
	item := outbound.ReviewPublication{OccurrenceID: in.PrecheckID, ReviewID: b.ReviewID, ContentID: b.ContentID, Kind: string(b.Kind), UserID: in.AuthorID, Type: producer.PrecheckCompleted, Outcome: "failed"}
	err := tx.QueryRowContext(ctx, codingPrecheckSQL, b.ContentID, in.AuthorID, b.ReviewID, b.RevisionID, b.DatasetID, b.ReferenceSolutionRevisionID, a.DatasetSHA256, a.TestCount, a.SourceSHA256, a.AttemptID, a.DatasetVersion, producer.Submitted).Scan(&item.Subject, &item.Origin, &item.OriginatingRequestID)
	if errors.Is(err, sql.ErrNoRows) {
		return d.ErrConflict
	}
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	if e.Target == d.Pending {
		item.Outcome = "passed"
	}
	receipt, err := json.Marshal(e)
	if err != nil {
		return d.ErrInvalid
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO public.review_prechecks
 (id,attempt_id,review_id,content_id,revision_id,outcome,dataset_id,reference_solution_revision_id,authority_receipt,completed_at)
 SELECT $1,$2,$3,$4,$5,$6,$7,$8,$9,t.at FROM (SELECT clock_timestamp() AS at) t
 WHERE t.at<(SELECT deadline FROM public.review_reference_dispatches WHERE attempt_id=$2)
 ON CONFLICT DO NOTHING RETURNING completed_at`,
		in.PrecheckID, a.AttemptID, b.ReviewID, b.ContentID, b.RevisionID, item.Outcome, b.DatasetID, b.ReferenceSolutionRevisionID, receipt).Scan(&item.OccurredAt)
	if errors.Is(err, sql.ErrNoRows) {
		return d.ErrConflict
	}
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	events := []outbound.ReviewPublication{item}
	if e.Target == d.Pending {
		pending := item
		pending.Type, pending.Outcome = producer.Pending, ""
		err = tx.QueryRowContext(ctx, `UPDATE public.content_reviews SET state='pending',successful_precheck_id=$2 WHERE id=$1 AND state='precheck' RETURNING pending_at`, b.ReviewID, in.PrecheckID).Scan(&pending.OccurredAt)
		if err != nil {
			return reviewUnitError(ctx, err)
		}
		events = append(events, pending)
	} else {
		var id string
		err = tx.QueryRowContext(ctx, `UPDATE public.content_reviews SET state='precheck_failed',terminal_precheck_id=$2 WHERE id=$1 AND state='precheck' RETURNING id`, b.ReviewID, in.PrecheckID).Scan(&id)
		if err != nil {
			return reviewUnitError(ctx, err)
		}
		err = tx.QueryRowContext(ctx, `DELETE FROM public.review_reservations WHERE review_id=$1 AND author_id=$2 RETURNING review_id`, b.ReviewID, in.AuthorID).Scan(&id)
		if err != nil {
			return reviewUnitError(ctx, err)
		}
	}
	return w.Publish(ctx, events)
}
