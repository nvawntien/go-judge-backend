package postgres

import (
	"context"
	"database/sql"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"gorm.io/gorm"
)

type reviewSQLTxKey struct{}
type reviewFailureKey struct{}
type reviewFailure struct{ err error }

// owningReviewSQLTx is used only by owning publication adapters. Both accepted
// transaction paths carry a failure latch; an ignored publication failure must
// never permit the business transaction to commit.
func owningReviewSQLTx(ctx context.Context) (*sql.Tx, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if unit, ok := ctx.Value(reviewSQLTxKey{}).(*reviewTransaction); ok && unit != nil && unit.tx != nil {
		if unit.failed != nil {
			return nil, unit.failed
		}
		return unit.tx, nil
	}
	if latch, ok := ctx.Value(reviewFailureKey{}).(*reviewFailure); !ok || latch == nil {
		return nil, reviewlifecycle.ErrUnavailable
	} else if latch.err != nil {
		return nil, latch.err
	}
	return owningProblemSQLTx(ctx)
}

func failReviewSQLTx(ctx context.Context, err error) {
	if err == nil {
		return
	}
	err = reviewWorkError(ctx, err)
	if unit, ok := ctx.Value(reviewSQLTxKey{}).(*reviewTransaction); ok && unit != nil && unit.failed == nil {
		unit.failed = err
	}
	if latch, ok := ctx.Value(reviewFailureKey{}).(*reviewFailure); ok && latch != nil && latch.err == nil {
		latch.err = err
	}
}

// owningProblemSQLTx extracts the exact existing business transaction. It never
// falls back to the pool or starts a new transaction. Unknown wrappers fail
// closed; the two supported forms are pinned to GORM1.31.1.
// This is not permission to acquire author locks after a legacy Problem lock:
// new review UoWs must retain author→content→review→publication lock order.
func owningProblemSQLTx(ctx context.Context) (*sql.Tx, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	g, ok := ctx.Value(problemTxKey{}).(*gorm.DB)
	if !ok || g == nil || g.Statement == nil || g.Error != nil {
		return nil, reviewlifecycle.ErrUnavailable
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
		return nil, reviewlifecycle.ErrUnavailable
	}
	return tx, nil
}
