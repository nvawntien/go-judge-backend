package postgres

import (
	"context"
	"database/sql"
	"errors"

	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// The UoW already holds the author and content locks. Answers lock Quiz first,
// so never wait here behind an answer that may need our content lock.
const reviewQuizApprovalSQL = `SELECT c.track,` + quizRevisionColumns + `
 FROM public.review_contents c
 JOIN public.quizzes q ON q.id=c.quiz_id AND q.author_id=c.author_id AND q.track=c.track
 JOIN public.content_reviews cr ON cr.id=c.current_review_id AND cr.content_id=c.id AND cr.author_id=c.author_id
 JOIN public.content_revisions r ON r.id=cr.revision_id AND r.content_id=c.id AND r.kind='quiz'
 JOIN public.quiz_revisions v ON v.revision_id=r.id AND v.validator_revision=cr.validator_revision
 JOIN public.review_prechecks pc ON pc.id=cr.successful_precheck_id AND pc.review_id=cr.id
   AND pc.content_id=c.id AND pc.revision_id=r.id AND pc.validator_revision=v.validator_revision
 WHERE c.id=$1 AND c.author_id=$2 AND c.kind='quiz' AND c.track IN ('dsa','beyond-leetcode')
   AND q.deleted_at IS NULL AND NOT q.is_hidden
   AND cr.id=$3 AND cr.kind='quiz' AND cr.state='claimed' AND cr.claimed_by=$4
   AND r.id=$5 AND c.draft_revision_id=r.id AND v.validator_revision=$6
   AND pc.outcome='passed' AND pc.dataset_id IS NULL AND pc.reference_solution_revision_id IS NULL
   AND pc.completed_at BETWEEN cr.submitted_at AND cr.pending_at
 FOR SHARE OF q NOWAIT`

func (t *reviewTransaction) checkQuizApproval(ctx context.Context, b reviewlifecycle.FrozenBinding) error {
	rev, err := scanQuizRevision(t.tx.QueryRowContext(ctx, reviewQuizApprovalSQL, b.ContentID, t.command.AuthorID, b.ReviewID, t.command.ActorID, b.RevisionID, b.ValidatorRevision))
	if errors.Is(err, sql.ErrNoRows) {
		return reviewlifecycle.ErrConflict
	}
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	if rev.ID() != b.RevisionID || rev.ContentID() != b.ContentID {
		return reviewlifecycle.ErrConflict
	}
	return ctx.Err()
}

// The anchor trigger requires the exact approved decision in decided state.
// Keep current_review_id for command replay and retain immutable older revisions.
const reviewPublishQuizSQL = `UPDATE public.review_contents SET public_revision_id=$2, draft_revision_id=NULL
 WHERE id=$1 AND kind='quiz' AND draft_revision_id=$2 AND current_review_id=$3`
