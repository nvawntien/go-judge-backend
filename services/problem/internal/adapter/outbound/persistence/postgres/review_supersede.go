package postgres

import (
	"context"

	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

const reviewSupersedeSQL = `UPDATE public.content_reviews r SET state='superseded'
 WHERE r.id=$1 AND r.content_id=$2 AND r.revision_id=$3 AND r.author_id=$4
 AND r.state IN ('precheck','pending','claimed') AND r.kind=$5
 AND r.dataset_id IS NOT DISTINCT FROM $6::uuid
 AND r.reference_solution_revision_id IS NOT DISTINCT FROM $7::uuid
 AND r.validator_revision IS NOT DISTINCT FROM $8::text
 AND EXISTS (SELECT 1 FROM public.review_contents c
 WHERE c.id=r.content_id AND c.current_review_id=r.id AND c.author_id=$4)`

func (t *reviewTransaction) Supersede(ctx context.Context, b reviewlifecycle.FrozenBinding) (err error) {
	defer func() {
		if err != nil && t.failed == nil {
			t.failed = err
		}
	}()
	if t.failed != nil {
		return t.failed
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	if t.command.Purpose != "supersede" || b.Validate() != nil || b.ContentID != t.command.ContentID || b.RevisionID != t.command.RevisionID {
		return reviewlifecycle.ErrInvalid
	}
	var dataset, solution, validator any
	if b.Kind == reviewlifecycle.Problem {
		dataset, solution = b.DatasetID, b.ReferenceSolutionRevisionID
	} else {
		validator = b.ValidatorRevision
	}
	statements := []struct {
		query string
		args  []any
	}{
		{reviewSupersedeSQL, []any{b.ReviewID, b.ContentID, b.RevisionID, t.command.AuthorID, string(b.Kind), dataset, solution, validator}},
		{reviewReservationReleaseSQL, []any{b.ReviewID, t.command.AuthorID}},
	}
	for _, statement := range statements {
		result, e := t.tx.ExecContext(ctx, statement.query, statement.args...)
		if e != nil {
			return reviewUnitError(ctx, e)
		}
		n, e := result.RowsAffected()
		if e != nil {
			return reviewUnitError(ctx, e)
		}
		if n != 1 {
			return reviewlifecycle.ErrConflict
		}
	}
	t.supersededReviewID = b.ReviewID
	return ctx.Err()
}
