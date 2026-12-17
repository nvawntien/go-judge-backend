//go:build problem_reservation_sql

package postgres

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
)

// Source prepared for the parent's focused SQL campaign. No daemon, migration,
// network listener or shared schema is created by this test harness.
func reservationSQLFixture(t *testing.T) (context.Context, *sql.DB) {
	t.Helper()
	if os.Getenv("PROBLEM_RESERVATION_DISPOSABLE_SQL_FIXTURE") != "1" || os.Getenv("PROBLEM_RESERVATION_SQL_FIXTURE_MARKER") != "codex8-contest-backend-20261211" {
		t.Skip("requires parent-marked local disposable PostgreSQL fixture")
	}
	config, err := pgx.ParseConfig("host=127.0.0.1 port=5432 dbname=postgres user=postgres sslmode=disable")
	if err != nil {
		t.Fatal("fixture configuration invalid")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)
	control := stdlib.OpenDB(*config)
	t.Cleanup(func() { control.Close() })
	var isolated bool
	if err := control.QueryRowContext(ctx, `SELECT inet_server_addr() = '127.0.0.1'::inet AND inet_server_port() = 5432 AND current_database() = 'postgres'`).Scan(&isolated); err != nil || !isolated {
		t.Fatal("requires explicitly marked local disposable PostgreSQL")
	}
	var suffix [8]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	schema := "problem_reservation_" + hex.EncodeToString(suffix[:])
	if _, err := control.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := control.ExecContext(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error("fixture cleanup failed")
		}
	})
	config.RuntimeParams["search_path"] = schema
	config.RuntimeParams["application_name"] = schema
	// Simple protocol is required only for multi-statement fixture DDL; application
	// calls still exercise database/sql transactions and parameterized SQL.
	config.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	db := stdlib.OpenDB(*config)
	db.SetMaxOpenConns(20)
	t.Cleanup(func() { db.Close() })
	// Use the owning existing schema, not an invented Problem table. Migration
	// qualification is scoped to this unique fixture schema; no public tables change.
	for _, version := range []string{"00001_initial_schema.sql", "00002_add_content_tracks.sql"} {
		path := filepath.Join(reservationSQLRoot(), "services", "problem", "migrations", version)
		migration, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		up := strings.Split(string(migration), "-- +goose Down")[0]
		up = strings.ReplaceAll(up, "public.", schema+".")
		if _, err := db.ExecContext(ctx, up); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO problems(id,title_slug,title,description,difficulty,time_limit,memory_limit,author_id,is_hidden) SELECT n,'fixture-'||n,'Fixture','Private fixture','easy',1,128,'fixture-author',true FROM generate_series(1,4) AS n`); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(reservationSQLRoot(), "services", "problem", "migrations", "00009_contest_reservations.sql")
	ddl, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, strings.Split(string(ddl), "-- +goose Down")[0]); err != nil {
		t.Fatal(err)
	}
	return ctx, db
}
func sqlReservationCommand(t *testing.T, ctx context.Context, db *sql.DB) reservation.Command {
	t.Helper()
	c := reservationCommand()
	var now time.Time
	if err := db.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		t.Fatal(err)
	}
	c.StartsAt = now.Add(time.Hour)
	c.EndsAt = c.StartsAt.Add(90 * time.Minute)
	return c
}
func TestContestReservationSQLConcurrentReplayAndReschedule(t *testing.T) {
	ctx, db := reservationSQLFixture(t)
	repo := NewContestReservationRepository(db)
	c := sqlReservationCommand(t, ctx, db)
	var wg sync.WaitGroup
	results := make(chan error, 16)
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e, err := repo.Apply(ctx, c)
			if err == nil && !e.Matches(c) {
				err = errors.New("replay evidence mismatch")
			}
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Fatal(err)
		}
	}
	var operations, claims int
	if err := db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM problem_contest_reservation_operations), (SELECT count(*) FROM problem_contest_reservation_claims)`).Scan(&operations, &claims); err != nil || operations != 1 || claims != 4 {
		t.Fatalf("atomic replay counts: %d/%d %v", operations, claims, err)
	}
	next := c.Canonical()
	next.Kind = reservation.Reschedule
	next.ExpectedRevision = 1
	next.OperationID = "10000000-0000-0000-0000-000000000003"
	next.StartsAt = next.StartsAt.Add(time.Hour)
	next.EndsAt = next.EndsAt.Add(time.Hour)
	if e, err := repo.Apply(ctx, next); err != nil || !e.Matches(next) {
		t.Fatalf("reschedule: %v", err)
	}
	if e, err := repo.Apply(ctx, c); err != nil || !e.Matches(c) {
		t.Fatalf("old immutable replay: %v", err)
	}
	drift := c.Canonical()
	drift.ProblemIDs[0] = 5
	if _, err := repo.Resolve(ctx, drift); !errors.Is(err, reservation.ErrConflict) {
		t.Fatalf("binding drift: %v", err)
	}
	foreign := c.Canonical()
	foreign.OperationID = "10000000-0000-0000-0000-000000000004"
	foreign.ContestID = "10000000-0000-0000-0000-000000000005"
	if _, err := repo.Apply(ctx, foreign); !errors.Is(err, reservation.ErrConflict) {
		t.Fatalf("foreign reservation: %v", err)
	}
}
func TestContestReservationSQLFourthClaimFailureRollsBack(t *testing.T) {
	ctx, db := reservationSQLFixture(t)
	repo := NewContestReservationRepository(db)
	c := sqlReservationCommand(t, ctx, db)
	if _, err := db.ExecContext(ctx, `CREATE FUNCTION reject_fourth_claim() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.problem_id = 4 THEN RAISE EXCEPTION 'fixture rollback'; END IF; RETURN NEW; END $$; CREATE TRIGGER reject_fourth_claim BEFORE INSERT ON problem_contest_reservation_claims FOR EACH ROW EXECUTE FUNCTION reject_fourth_claim()`); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.Apply(ctx, c); err == nil {
		t.Fatal("injected fourth-claim failure did not fail")
	}
	for _, table := range []string{"problem_contest_reservations", "problem_contest_reservation_operation_keys", "problem_contest_reservation_operations", "problem_contest_reservation_claims"} {
		var count int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != 0 {
			t.Fatalf("partial commit in %s: %d %v", table, count, err)
		}
	}
	if e, err := repo.Resolve(ctx, c); err != nil || e != nil {
		t.Fatalf("failed operation should be UNKNOWN: %v %v", e, err)
	}
	if _, err := db.ExecContext(ctx, `DROP TRIGGER reject_fourth_claim ON problem_contest_reservation_claims`); err != nil {
		t.Fatal(err)
	}
	if e, err := repo.Apply(ctx, c); err != nil || !e.Matches(c) {
		t.Fatalf("retry: %v", err)
	}
}
func TestContestReservationSQLCompetingOwners(t *testing.T) {
	ctx, db := reservationSQLFixture(t)
	repo := NewContestReservationRepository(db)
	left := sqlReservationCommand(t, ctx, db)
	right := left.Canonical()
	right.OperationID = "10000000-0000-0000-0000-000000000003"
	right.ContestID = "10000000-0000-0000-0000-000000000004"
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, c := range []reservation.Command{left, right} {
		go func() { <-start; _, err := repo.Apply(ctx, c); results <- err }()
	}
	close(start)
	successes, conflicts := 0, 0
	for range 2 {
		err := <-results
		switch {
		case err == nil:
			successes++
		case errors.Is(err, reservation.ErrConflict):
			conflicts++
		default:
			t.Fatalf("unexpected result: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("race results %d successes %d conflicts", successes, conflicts)
	}
	var count, owners int
	if err := db.QueryRowContext(ctx, `SELECT count(*),count(DISTINCT contest_id) FROM problem_contest_reservation_claims`).Scan(&count, &owners); err != nil || count != 4 || owners != 1 {
		t.Fatalf("split ownership: %d %d %v", count, owners, err)
	}
}

// A static test binary can read the three source SQL files from the parent's
// copied checkout root; no Go toolchain is needed inside the disposable container.
func reservationSQLRoot() string {
	if root := os.Getenv("PROBLEM_RESERVATION_SQL_ROOT"); root != "" {
		return root
	}
	return filepath.Join("..", "..", "..", "..", "..", "..", "..")
}
func TestContestReservationSQLHiddenAdmissionMetadata(t *testing.T) {
	ctx, db := reservationSQLFixture(t)
	repo := NewContestReservationRepository(db)
	c := sqlReservationCommand(t, ctx, db)
	var now time.Time
	if err := db.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		t.Fatal(err)
	}
	c.StartsAt = now.Add(time.Second)
	c.EndsAt = c.StartsAt.Add(90 * time.Minute)
	if _, err := repo.Apply(ctx, c); err != nil {
		t.Fatal(err)
	}
	a := metadataAdmission(c)
	if _, err := repo.GetSubmissionMetadata(ctx, a); !errors.Is(err, reservation.ErrConflict) {
		t.Fatalf("prestart metadata: %v", err)
	}
	if _, err := db.ExecContext(ctx, `SELECT pg_sleep(GREATEST(0,EXTRACT(EPOCH FROM ($1::timestamptz-clock_timestamp()))))`, c.StartsAt); err != nil {
		t.Fatal(err)
	}
	result, err := repo.GetSubmissionMetadata(ctx, a)
	if err != nil || result.ID != a.ProblemID || result.Slug != "fixture-2" || result.TimeLimit != 1 || result.MemoryLimit != 128 {
		t.Fatalf("metadata: %+v %v", result, err)
	}
	var hidden bool
	if err := db.QueryRowContext(ctx, `SELECT is_hidden FROM problems WHERE id=$1`, a.ProblemID).Scan(&hidden); err != nil || !hidden {
		t.Fatalf("visibility changed: %v", err)
	}
	a.AdmittedAt = c.EndsAt
	if _, err := repo.GetSubmissionMetadata(ctx, a); !errors.Is(err, reservation.ErrConflict) {
		t.Fatalf("end boundary: %v", err)
	}
}
