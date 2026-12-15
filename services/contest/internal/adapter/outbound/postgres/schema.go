package postgres

import (
	"context"
	"database/sql"

	"go-judge-system/pkg/schema"
	"go-judge-system/services/contest/internal/application"
)

const ExpectedSchemaVersion = 2
const FocusSchemaVersion = 3

func VerifyFocusSchema(ctx context.Context, db *sql.DB) error {
	return schema.VerifyVersion(ctx, db, "contest_db", FocusSchemaVersion)
}

// VerifySchema only reads the official Goose ledger. Runtime installs no DDL.
func VerifySchema(ctx context.Context, db *sql.DB) error {
	return schema.VerifyVersion(ctx, db, "contest_db", ExpectedSchemaVersion)
}

// VerifyWritablePrimary checks the connection used by this statement. Startup
// probes the pool, while each authority transaction must check its own session.
func VerifyWritablePrimary(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) error {
	var recovering, readOnly bool
	if err := q.QueryRowContext(ctx, `SELECT pg_is_in_recovery(), current_setting('transaction_read_only')::boolean`).Scan(&recovering, &readOnly); err != nil || recovering || readOnly {
		return application.ErrUnavailable
	}
	return nil
}
