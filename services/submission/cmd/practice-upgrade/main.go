// Command practice-upgrade is packaged only for the offline migration Job.
// It consumes the already claimed single-use writer environment from Goose.
package main

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"time"

	"go-judge-system/services/submission/internal/adapter/outbound/persistence/postgres"
	_ "gorm.io/driver/postgres" // register pgx without accepting a DSN argument
)

func run(ctx context.Context) error {
	if len(os.Args) != 1 || os.Getenv("PGDATABASE") != "submission_db" ||
		os.Getenv("PGHOST") != "postgres.astracode-app.svc" || os.Getenv("PGSSLMODE") != "verify-full" ||
		os.Getenv("PGSSLROOTCERT") != "/run/astra/pg-ca/ca.crt" {
		return errors.New("invalid migration environment")
	}
	db, err := sql.Open("pgx", "dbname=submission_db sslmode=verify-full host=postgres.astracode-app.svc sslrootcert=/run/astra/pg-ca/ca.crt")
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SET LOCAL ROLE submission_owner`); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `SET LOCAL search_path=pg_catalog,public,pg_temp`); err != nil {
		return err
	}
	// The same control session must still hold the operation at commit.
	if _, err = tx.ExecContext(ctx, `SELECT astra_control.guard_practice_upgrade()`); err != nil {
		return err
	}
	if err = postgres.AdvancePracticeMappings(ctx, db, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	err := run(ctx)
	cancel()
	if err != nil {
		os.Exit(1)
	}
}
