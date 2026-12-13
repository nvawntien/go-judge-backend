package postgres

import (
	"context"
	"database/sql"

	"go-judge-system/pkg/schema"
)

const ExpectedSchemaVersion = 1

// VerifySchema only reads the official Goose ledger. Runtime installs no DDL.
func VerifySchema(ctx context.Context, db *sql.DB) error {
	return schema.VerifyVersion(ctx, db, "contest_db", ExpectedSchemaVersion)
}
