package postgres

import (
	"context"
	"fmt"

	"go-judge-system/services/submission/internal/application/port/outbound"

	"gorm.io/gorm"
)

type txKey struct{}

type transactionManager struct {
	db *gorm.DB
}

func NewTransactionManager(db *gorm.DB) outbound.TransactionManager {
	return &transactionManager{db: db}
}

func (tm *transactionManager) ExecuteInTx(ctx context.Context, fn func(txCtx context.Context) error) error {
	err := tm.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txCtx := context.WithValue(ctx, txKey{}, tx)
		publicationFailure := &submissionPublicationFailure{}
		txCtx = context.WithValue(txCtx, submissionPublicationFailureKey{}, publicationFailure)
		if err := fn(txCtx); err != nil {
			return err
		}
		if publicationFailure.err != nil {
			return publicationFailure.err
		}
		return txCtx.Err()
	})
	if err != nil {
		return fmt.Errorf("execute transaction: %w", err)
	}
	return nil
}

// getDB is a helper for repositories to retrieve a transaction from context if it exists,
// otherwise it returns the default DB connection.
func getDB(ctx context.Context, defaultDB *gorm.DB) *gorm.DB {
	if tx, ok := ctx.Value(txKey{}).(*gorm.DB); ok {
		return tx
	}
	return defaultDB.WithContext(ctx)
}
