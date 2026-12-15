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
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// QuizPrecheckInput is an internal command for an already admitted review.
// The caller supplies trusted identities, never the outcome or Quiz payload.
type QuizPrecheckInput struct {
	CommandID, PrecheckID, AttemptID string
	AuthorID, ActorID                string
	Binding                          reviewlifecycle.FrozenBinding
}

// CompleteQuizPrecheck replays the original command before consulting mutable
// state. A retry must keep all identities, including the attempt and result.
func (u *ReviewUnitOfWork) CompleteQuizPrecheck(ctx context.Context, w *ReviewPublicationWriter, in QuizPrecheckInput) (reviewlifecycle.Outcome, error) {
	b := in.Binding
	if b.Kind != reviewlifecycle.Quiz || b.Validate() != nil || !quizUUID(in.PrecheckID) || !quizUUID(in.AttemptID) {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrInvalid
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrInvalid
	}
	sum := sha256.Sum256(raw)
	c := reviewlifecycle.Command{ID: in.CommandID, AuthorID: in.AuthorID, ActorID: in.ActorID, ContentID: b.ContentID, RevisionID: b.RevisionID, Purpose: "complete-precheck", PayloadSHA256: hex.EncodeToString(sum[:])}
	return u.Execute(ctx, c, func(ctx context.Context, _ outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
		tx, err := owningReviewSQLTx(ctx)
		if err != nil {
			return reviewlifecycle.Outcome{}, err
		}
		if err = completeQuizPrecheck(ctx, tx, w, in); err != nil {
			return reviewlifecycle.Outcome{}, err
		}
		return reviewlifecycle.Outcome{ID: in.PrecheckID}, nil
	})
}

// Admission was valid at submission, not necessarily at completion. Keep the
// reservation through Pending. As in approval, never wait behind a Quiz answer
// which may itself be waiting for our content lock.
const quizPrecheckSQL = `SELECT q.id::text,j.origin,COALESCE(j.originating_request_id,''),c.track,` + quizRevisionColumns + `
 FROM public.review_contents c
 JOIN public.quizzes q ON q.id=c.quiz_id AND q.author_id=c.author_id AND q.track=c.track
 JOIN public.content_reviews cr ON cr.id=c.current_review_id AND cr.content_id=c.id AND cr.author_id=c.author_id
 JOIN public.content_revisions r ON r.id=cr.revision_id AND r.content_id=c.id AND r.kind='quiz'
 JOIN public.quiz_revisions v ON v.revision_id=r.id AND v.validator_revision=cr.validator_revision
 JOIN public.review_admissions a ON a.id=cr.admission_id AND a.review_id=cr.id AND a.author_id=c.author_id
    AND a.content_id=c.id AND a.revision_id=r.id AND a.observed_at<=cr.submitted_at AND cr.submitted_at<a.valid_until
 JOIN public.review_reservations held ON held.review_id=cr.id AND held.author_id=c.author_id
 JOIN public.review_publication_facts j ON j.review_id=cr.id AND j.content_id=c.id AND j.full_type=$6
 WHERE c.id=$1 AND c.author_id=$2 AND c.kind='quiz' AND c.track IN ('dsa','beyond-leetcode')
   AND q.deleted_at IS NULL AND NOT q.is_hidden
   AND cr.id=$3 AND cr.kind='quiz' AND cr.state='precheck'
   AND r.id=$4 AND c.draft_revision_id=r.id AND v.validator_revision=$5
 FOR UPDATE OF cr FOR SHARE OF q NOWAIT`

func completeQuizPrecheck(ctx context.Context, tx *sql.Tx, w *ReviewPublicationWriter, in QuizPrecheckInput) error {
	b := in.Binding
	pass := outbound.ReviewPublication{OccurrenceID: in.PrecheckID, ReviewID: b.ReviewID, ContentID: b.ContentID, Kind: string(b.Kind), UserID: in.AuthorID, Type: producer.PrecheckCompleted, Outcome: "passed"}
	row := tx.QueryRowContext(ctx, quizPrecheckSQL, b.ContentID, in.AuthorID, b.ReviewID, b.RevisionID, b.ValidatorRevision, producer.Submitted)
	rev, err := scanQuizRevision(row, &pass.Subject, &pass.Origin, &pass.OriginatingRequestID)
	if errors.Is(err, sql.ErrNoRows) {
		return reviewlifecycle.ErrConflict
	}
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	evidence, err := community.QuizStructuralPrecheck(in.AttemptID, b, rev)
	if err != nil {
		return err
	}
	receipt, err := json.Marshal(evidence)
	if err != nil {
		return reviewlifecycle.ErrUnavailable
	}
	err = tx.QueryRowContext(ctx, `INSERT INTO public.review_prechecks
 (id,attempt_id,review_id,content_id,revision_id,outcome,validator_revision,authority_receipt,completed_at)
 VALUES($1,$2,$3,$4,$5,'passed',$6,$7,clock_timestamp())
 ON CONFLICT DO NOTHING RETURNING completed_at`, in.PrecheckID, evidence.AttemptID, b.ReviewID, b.ContentID, b.RevisionID, evidence.ValidatorRevision, receipt).Scan(&pass.OccurredAt)
	if errors.Is(err, sql.ErrNoRows) {
		return reviewlifecycle.ErrConflict
	}
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	pending := pass
	pending.Type, pending.Outcome = producer.Pending, ""
	err = tx.QueryRowContext(ctx, `UPDATE public.content_reviews SET state='pending',successful_precheck_id=$2
 WHERE id=$1 AND state='precheck' RETURNING pending_at`, b.ReviewID, in.PrecheckID).Scan(&pending.OccurredAt)
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	return w.Publish(ctx, []outbound.ReviewPublication{pass, pending})
}
