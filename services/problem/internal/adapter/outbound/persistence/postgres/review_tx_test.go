package postgres

import (
	"context"
	"database/sql"
	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"gorm.io/gorm"
	"testing"
)

func TestOwningProblemSQLTransactionBridge(t *testing.T) {
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m.ExpectBegin()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	for _, pool := range []gorm.ConnPool{tx, &gorm.PreparedStmtTX{Tx: tx}} {
		ctx := context.WithValue(context.Background(), problemTxKey{}, &gorm.DB{Statement: &gorm.Statement{ConnPool: pool}})
		got, err := owningProblemSQLTx(ctx)
		if err != nil || got != tx {
			t.Fatalf("owning transaction changed: %v", err)
		}
	}
	m.ExpectRollback()
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOwningProblemSQLBridgeRefusesFallback(t *testing.T) {
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var nilTx *sql.Tx
	var nilPrepared *gorm.PreparedStmtTX
	cases := []context.Context{context.Background(), context.WithValue(context.Background(), problemTxKey{}, "untrusted"), context.WithValue(context.Background(), problemTxKey{}, (*gorm.DB)(nil)), context.WithValue(context.Background(), problemTxKey{}, &gorm.DB{})}
	for _, pool := range []gorm.ConnPool{db, nilTx, nilPrepared, &gorm.PreparedStmtTX{}} {
		cases = append(cases, context.WithValue(context.Background(), problemTxKey{}, &gorm.DB{Statement: &gorm.Statement{ConnPool: pool}}))
	}
	for i, ctx := range cases {
		if tx, err := owningProblemSQLTx(ctx); err != reviewlifecycle.ErrUnavailable || tx != nil {
			t.Fatalf("fallback case%d accepted: %v", i, err)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := owningProblemSQLTx(ctx); err != context.Canceled {
		t.Fatal(err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestOwningPublicationBridgeRequiresFailureLatch(t *testing.T) {
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	m.ExpectBegin()
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.WithValue(context.Background(), problemTxKey{}, &gorm.DB{Statement: &gorm.Statement{ConnPool: tx}})
	if got, err := owningReviewSQLTx(ctx); got != nil || err != reviewlifecycle.ErrUnavailable {
		t.Fatal("unlatched legacy bridge accepted")
	}
	latch := &reviewFailure{}
	ctx = context.WithValue(ctx, reviewFailureKey{}, latch)
	if got, err := owningReviewSQLTx(ctx); got != tx || err != nil {
		t.Fatal("lost exact legacy tx")
	}
	failReviewSQLTx(ctx, reviewlifecycle.ErrConflict)
	if latch.err != reviewlifecycle.ErrConflict {
		t.Fatal("legacy commit latch missing")
	}
	m.ExpectRollback()
	_ = tx.Rollback()
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
