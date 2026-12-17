package postgres

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// ReviewUnitOfWork uses only the owning PRIMARY. No schema installation or
// listener composition occurs here. Lifecycle use cases must provide accepted
// authority and required same-transaction publications before adopting it.
type ReviewUnitOfWork struct{ primary *sql.DB }

const reviewUnitBudget = 2 * time.Second

var _ outbound.ReviewUnitOfWork = (*ReviewUnitOfWork)(nil)

func NewReviewUnitOfWork(primary *sql.DB) (*ReviewUnitOfWork, error) {
	if primary == nil {
		return nil, reviewlifecycle.ErrInvalid
	}
	return &ReviewUnitOfWork{primary: primary}, nil
}

const reviewAuthorInsert = `INSERT INTO public.review_author_admission_locks (author_id) VALUES ($1) ON CONFLICT DO NOTHING`
const reviewAuthorLock = `SELECT author_id::text FROM public.review_author_admission_locks WHERE author_id=$1 FOR UPDATE`
const reviewContentLock = `SELECT author_id::text FROM public.review_contents WHERE id=$1 FOR UPDATE`
const reviewCommandRead = `SELECT author_id::text, actor_id::text, content_id::text, revision_id::text, purpose, payload_sha256, outcome_id::text FROM public.review_commands WHERE command_id=$1`
const reviewCommandInsert = `INSERT INTO public.review_commands (command_id, author_id, actor_id, content_id, revision_id, purpose, payload_sha256, outcome_id) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`

func readReviewCommand(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, c reviewlifecycle.Command) (reviewlifecycle.Outcome, error) {
	stored := reviewlifecycle.Command{ID: c.ID}
	var outcome reviewlifecycle.Outcome
	err := q.QueryRowContext(ctx, reviewCommandRead, c.ID).Scan(&stored.AuthorID, &stored.ActorID, &stored.ContentID, &stored.RevisionID, &stored.Purpose, &stored.PayloadSHA256, &outcome.ID)
	if err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	if stored != c || outcome.Validate() != nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrConflict
	}
	return outcome, nil
}

// Recover never recreates missing commands or consults a replica. Absence is
// unavailable, not permission to issue a new identity after an uncertain commit.
func (u *ReviewUnitOfWork) Recover(ctx context.Context, c reviewlifecycle.Command) (reviewlifecycle.Outcome, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewUnitBudget)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	if u == nil || u.primary == nil || c.Validate() != nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrInvalid
	}
	o, err := readReviewCommand(ctx, u.primary, c)
	if err != nil {
		return reviewlifecycle.Outcome{}, reviewUnitError(ctx, err)
	}
	if err = ctx.Err(); err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	return o, nil
}

func (u *ReviewUnitOfWork) Execute(ctx context.Context, c reviewlifecycle.Command, work func(context.Context, outbound.ReviewTransaction) (reviewlifecycle.Outcome, error)) (reviewlifecycle.Outcome, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewUnitBudget)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	if u == nil || u.primary == nil || c.Validate() != nil || work == nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrInvalid
	}
	tx, err := u.primary.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return reviewlifecycle.Outcome{}, reviewUnitError(ctx, err)
	}
	defer tx.Rollback()
	// All lifecycle writers acquire the same author row first, including replay.
	if _, err = tx.ExecContext(ctx, reviewAuthorInsert, c.AuthorID); err != nil {
		return reviewlifecycle.Outcome{}, reviewUnitError(ctx, err)
	}
	var author string
	if err = tx.QueryRowContext(ctx, reviewAuthorLock, c.AuthorID).Scan(&author); err != nil {
		return reviewlifecycle.Outcome{}, reviewUnitError(ctx, err)
	}
	if author != c.AuthorID {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrConflict
	}
	if err = tx.QueryRowContext(ctx, reviewContentLock, c.ContentID).Scan(&author); err != nil {
		return reviewlifecycle.Outcome{}, reviewUnitError(ctx, err)
	}
	if author != c.AuthorID {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrConflict
	}
	previous, err := readReviewCommand(ctx, tx, c)
	if err == nil {
		if e := ctx.Err(); e != nil {
			return reviewlifecycle.Outcome{}, e
		}
		return previous, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return reviewlifecycle.Outcome{}, reviewUnitError(ctx, err)
	}
	unit := &reviewTransaction{tx: tx, command: c}
	workCtx := context.WithValue(ctx, reviewSQLTxKey{}, unit)
	o, err := work(workCtx, unit)
	if err != nil {
		return reviewlifecycle.Outcome{}, reviewWorkError(ctx, err)
	}
	if unit.failed != nil {
		return reviewlifecycle.Outcome{}, unit.failed
	}
	if unit.supersededReviewID != "" && o.ID != unit.supersededReviewID {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrInvalid
	}
	if unit.decisionID != "" {
		if o.ID != unit.decisionID {
			return reviewlifecycle.Outcome{}, reviewlifecycle.ErrInvalid
		}
		var complete bool
		var durableCategory, emittedCategory sql.NullString
		if err = tx.QueryRowContext(ctx, reviewDecisionPublicationSQL, unit.reviewID, unit.decisionID).Scan(&complete, &durableCategory, &emittedCategory); err != nil {
			return reviewlifecycle.Outcome{}, reviewUnitError(ctx, err)
		}
		if !complete || durableCategory != emittedCategory {
			return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
		}
	}
	if o.Validate() != nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrInvalid
	}
	if _, err = tx.ExecContext(ctx, reviewCommandInsert, c.ID, c.AuthorID, c.ActorID, c.ContentID, c.RevisionID, c.Purpose, c.PayloadSHA256, o.ID); err != nil {
		return reviewlifecycle.Outcome{}, reviewUnitError(ctx, err)
	}
	if err = ctx.Err(); err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	if err = tx.Commit(); err != nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrCommitUncertain
	}
	// Cancellation after successful commit must be resolved with the same command.
	if err = ctx.Err(); err != nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrCommitUncertain
	}
	return o, nil
}

type reviewTransaction struct {
	tx                   *sql.Tx
	command              reviewlifecycle.Command
	failed               error
	reviewID, decisionID string
	supersededReviewID   string
}

const reviewDecisionInsertSQL = `INSERT INTO public.review_decisions (id,review_id,content_id,revision_id,decided_by,decision_type,category,reason,comment,decided_at)
 SELECT $1,r.id,r.content_id,r.revision_id,$5,$6,$7,$8,$9,clock_timestamp() FROM public.content_reviews r
 JOIN public.review_contents c ON c.id=r.content_id AND c.current_review_id=r.id
 WHERE r.id=$2 AND r.content_id=$3 AND r.revision_id=$4 AND r.state='claimed' AND r.claimed_by=$5
 AND c.author_id=$10 AND r.kind=$11 AND r.dataset_id IS NOT DISTINCT FROM $12::uuid
 AND r.reference_solution_revision_id IS NOT DISTINCT FROM $13::uuid AND r.validator_revision IS NOT DISTINCT FROM $14::text RETURNING decided_at`
const reviewDecisionStateSQL = `UPDATE public.content_reviews SET state='decided' WHERE id=$1 AND state='claimed' AND claimed_by=$2`
const reviewReservationReleaseSQL = `DELETE FROM public.review_reservations WHERE review_id=$1 AND author_id=$2`
const reviewChangesDraftSQL = `UPDATE public.review_contents SET draft_revision_id=$2 WHERE id=$1 AND current_review_id=$3`
const reviewDecisionPublicationSQL = `SELECT EXISTS (SELECT 1 FROM public.review_publication_facts j JOIN public.review_decisions d ON d.review_id=j.review_id
 WHERE j.review_id=$1 AND j.full_type='astracode.problem.moderation-decided.v1' AND j.occurrence_id=$2 AND d.id=$2 AND (convert_from(j.payload,'UTF8')::jsonb->'data'->>'decision_id')=d.id::text
 AND (convert_from(j.payload,'UTF8')::jsonb->'data'->>'decision')=d.decision_type
 AND (convert_from(j.payload,'UTF8')::jsonb->'data'->>'reason_category') IS NOT DISTINCT FROM d.category
 AND (convert_from(j.payload,'UTF8')::jsonb->>'time')::timestamptz=d.decided_at),
 (SELECT category FROM public.review_decisions WHERE review_id=$1 AND id=$2),
 (SELECT convert_from(payload,'UTF8')::jsonb->'data'->>'reason_category' FROM public.review_publication_facts
  WHERE review_id=$1 AND full_type='astracode.problem.moderation-decided.v1' AND occurrence_id=$2)`

func (t *reviewTransaction) Decide(ctx context.Context, b reviewlifecycle.FrozenBinding, d reviewlifecycle.Decision) (receipt reviewlifecycle.DecisionReceipt, err error) {
	defer func() {
		if err != nil && t.failed == nil {
			t.failed = err
		}
	}()
	if t.failed != nil {
		return receipt, t.failed
	}
	if err = ctx.Err(); err != nil {
		return receipt, err
	}
	if t.command.Purpose != "decide" || b.Validate() != nil || d.Validate() != nil || b.ContentID != t.command.ContentID || b.RevisionID != t.command.RevisionID {
		return receipt, reviewlifecycle.ErrInvalid
	}
	var approvedProblem int64
	if d.Type == "approved" {
		if b.Kind == reviewlifecycle.Problem {
			approvedProblem, err = t.checkCodingApproval(ctx, b)
		} else {
			err = t.checkQuizApproval(ctx, b)
		}
		if err != nil {
			return receipt, err
		}
	}
	var dataset, solution, validator, category any
	if b.Kind == reviewlifecycle.Problem {
		dataset = b.DatasetID
		solution = b.ReferenceSolutionRevisionID
	} else {
		validator = b.ValidatorRevision
	}
	if d.Category != "" {
		category = d.Category
	}
	err = t.tx.QueryRowContext(ctx, reviewDecisionInsertSQL, d.ID, b.ReviewID, b.ContentID, b.RevisionID, t.command.ActorID, d.Type, category, d.Reason, d.Comment, t.command.AuthorID, string(b.Kind), dataset, solution, validator).Scan(&receipt.DecidedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return reviewlifecycle.DecisionReceipt{}, reviewlifecycle.ErrConflict
	}
	if err != nil {
		return reviewlifecycle.DecisionReceipt{}, reviewUnitError(ctx, err)
	}
	type statement struct {
		sql  string
		args []any
	}
	statements := []statement{
		{reviewDecisionStateSQL, []any{b.ReviewID, t.command.ActorID}},
		{reviewReservationReleaseSQL, []any{b.ReviewID, t.command.AuthorID}},
	}
	if d.Type == "approved" {
		if b.Kind == reviewlifecycle.Quiz {
			statements = append(statements, statement{reviewPublishQuizSQL, []any{b.ContentID, b.RevisionID, b.ReviewID}})
		} else {
			statements = append(statements, statement{codingPublishPointer, []any{b.ContentID, b.RevisionID, b.ReviewID}}, statement{codingPublishProblem, []any{approvedProblem}})
		}
	}
	if d.Type == "changes_requested" {
		statements = append(statements, statement{reviewChangesDraftSQL, []any{b.ContentID, b.RevisionID, b.ReviewID}})
	}
	for _, statement := range statements {
		r, e := t.tx.ExecContext(ctx, statement.sql, statement.args...)
		if e != nil {
			return reviewlifecycle.DecisionReceipt{}, reviewUnitError(ctx, e)
		}
		n, e := r.RowsAffected()
		if e != nil {
			return reviewlifecycle.DecisionReceipt{}, reviewUnitError(ctx, e)
		}
		if n != 1 {
			return reviewlifecycle.DecisionReceipt{}, reviewlifecycle.ErrConflict
		}
	}
	t.reviewID, t.decisionID = b.ReviewID, d.ID
	receipt.ID = d.ID
	return receipt, ctx.Err()
}

const reviewReserveRead = `SELECT r.kind, r.dataset_id::text, r.reference_solution_revision_id::text, r.validator_revision, r.state FROM public.content_reviews r JOIN public.review_contents c ON c.id=r.content_id AND c.current_review_id=r.id WHERE r.id=$1 AND r.content_id=$2 AND r.revision_id=$3 AND c.author_id=$4 FOR UPDATE OF r`
const reviewReserveExisting = `SELECT author_id::text FROM public.review_reservations WHERE review_id=$1`
const reviewReserveInsert = `INSERT INTO public.review_reservations (review_id, author_id, slot) SELECT $1,$2,s.slot FROM generate_series(1,3) AS s(slot) WHERE NOT EXISTS (SELECT 1 FROM public.review_reservations held WHERE held.author_id=$2 AND held.slot=s.slot) ORDER BY s.slot LIMIT 1`

func (t *reviewTransaction) Reserve(ctx context.Context, b reviewlifecycle.FrozenBinding) (err error) {
	defer func() {
		if err != nil && t.failed == nil {
			t.failed = err
		}
	}()
	if t.failed != nil {
		return t.failed
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if b.Validate() != nil || b.ContentID != t.command.ContentID || b.RevisionID != t.command.RevisionID {
		return reviewlifecycle.ErrInvalid
	}
	var kind, state string
	var dataset, solution, validator sql.NullString
	if err := t.tx.QueryRowContext(ctx, reviewReserveRead, b.ReviewID, b.ContentID, b.RevisionID, t.command.AuthorID).Scan(&kind, &dataset, &solution, &validator, &state); err != nil {
		return reviewUnitError(ctx, err)
	}
	if kind != string(b.Kind) || dataset.String != b.DatasetID || solution.String != b.ReferenceSolutionRevisionID || validator.String != b.ValidatorRevision || state != string(reviewlifecycle.Precheck) {
		return reviewlifecycle.ErrConflict
	}
	if (b.Kind == reviewlifecycle.Quiz && (dataset.Valid || solution.Valid || !validator.Valid)) ||
		(b.Kind == reviewlifecycle.Problem && (!dataset.Valid || !solution.Valid || validator.Valid)) {
		return reviewlifecycle.ErrConflict
	}
	var author string
	err = t.tx.QueryRowContext(ctx, reviewReserveExisting, b.ReviewID).Scan(&author)
	if err == nil {
		if author != t.command.AuthorID {
			return reviewlifecycle.ErrConflict
		}
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return reviewUnitError(ctx, err)
	}
	r, err := t.tx.ExecContext(ctx, reviewReserveInsert, b.ReviewID, t.command.AuthorID)
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	n, err := r.RowsAffected()
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	if n != 1 {
		return reviewlifecycle.ErrLimit
	}
	return ctx.Err()
}

const reviewClaimSQL = `UPDATE public.content_reviews r SET state='claimed', claimed_by=$4, claimed_at=clock_timestamp()
 WHERE r.id=$1 AND r.content_id=$2 AND r.revision_id=$3 AND r.state='pending'
 AND r.kind=$5 AND r.dataset_id IS NOT DISTINCT FROM $6::uuid
 AND r.reference_solution_revision_id IS NOT DISTINCT FROM $7::uuid
 AND r.validator_revision IS NOT DISTINCT FROM $8::text AND r.successful_precheck_id IS NOT NULL
 AND EXISTS (SELECT 1 FROM public.review_contents c WHERE c.id=r.content_id AND c.current_review_id=r.id AND c.author_id=$9)`

func (t *reviewTransaction) Claim(ctx context.Context, b reviewlifecycle.FrozenBinding) (err error) {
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
	if t.command.Purpose != "claim" || b.Validate() != nil || b.ContentID != t.command.ContentID || b.RevisionID != t.command.RevisionID {
		return reviewlifecycle.ErrInvalid
	}
	var dataset, solution, validator any
	if b.Kind == reviewlifecycle.Problem {
		dataset = b.DatasetID
		solution = b.ReferenceSolutionRevisionID
	} else {
		validator = b.ValidatorRevision
	}
	r, err := t.tx.ExecContext(ctx, reviewClaimSQL, b.ReviewID, b.ContentID, b.RevisionID, t.command.ActorID, string(b.Kind), dataset, solution, validator, t.command.AuthorID)
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	n, err := r.RowsAffected()
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	if n != 1 {
		return reviewlifecycle.ErrConflict
	}
	return ctx.Err()
}

func reviewWorkError(ctx context.Context, err error) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	for _, allowed := range []error{reviewlifecycle.ErrInvalid, reviewlifecycle.ErrConflict, reviewlifecycle.ErrLimit, reviewlifecycle.ErrUnavailable, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, allowed) {
			return allowed
		}
	}
	return reviewlifecycle.ErrUnavailable
}

func reviewUnitError(ctx context.Context, err error) error {
	if e := ctx.Err(); e != nil {
		return e
	}
	if errors.Is(err, reviewlifecycle.ErrConflict) {
		return reviewlifecycle.ErrConflict
	}
	return reviewlifecycle.ErrUnavailable
}
