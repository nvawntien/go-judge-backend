package postgres

import (
	"context"
	"database/sql"
	"errors"

	"go-judge-system/pkg/outbox"
	shared "go-judge-system/pkg/outbox/postgres"
	"gorm.io/gorm"
)

type submissionPublicationFailureKey struct{}
type submissionPublicationFailure struct{ err error }

// EnqueueSubmissionPublication reuses the accepted shared store in the exact
// existing Submission transaction. It never starts a transaction or falls back
// to the pool. Every publication error prevents commit, even if ignored by work.
// Producer schema validation and stable fact identities belong to the caller.
func EnqueueSubmissionPublication(ctx context.Context, store *shared.Store, prepared outbox.Prepared) (err error) {
	latch, ok := ctx.Value(submissionPublicationFailureKey{}).(*submissionPublicationFailure)
	if !ok || latch == nil {
		return outbox.ErrInvalid
	}
	defer func() {
		if err != nil && latch.err == nil {
			latch.err = err
		}
	}()
	if latch.err != nil {
		return latch.err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	g, ok := ctx.Value(txKey{}).(*gorm.DB)
	if !ok || g == nil || g.Error != nil || g.Statement == nil || store == nil {
		return outbox.ErrInvalid
	}
	var tx *sql.Tx
	switch pool := g.Statement.ConnPool.(type) {
	case *sql.Tx:
		tx = pool
	case *gorm.PreparedStmtTX:
		if pool != nil {
			tx, _ = pool.Tx.(*sql.Tx)
		}
	}
	if tx == nil {
		return outbox.ErrInvalid
	}
	err = store.Enqueue(ctx, tx, prepared)
	if err != nil {
		for _, allowed := range []error{outbox.ErrInvalid, outbox.ErrMapping, context.Canceled, context.DeadlineExceeded} {
			if errors.Is(err, allowed) {
				return allowed
			}
		}
		return outbox.ErrStorage
	}
	return ctx.Err()
}
