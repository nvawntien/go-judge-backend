package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

func TestTransactWaitsForOwningLockAndSanitizesCommitFailure(t *testing.T) {
	ctx := context.Background()
	conn := &testConnection{
		commitError: errors.New("private driver diagnostic"),
	}
	db := sql.OpenDB(testConnector{conn})
	t.Cleanup(func() { _ = db.Close() })

	err := New(db, nil).Transact(ctx, "14116bdd-9bc4-442f-b71e-81e200f560d8", func(tx application.Tx) error {
		if !conn.locked {
			t.Fatal("transaction callback ran before acquiring anchor")
		}
		_, err := tx.Now()
		return err
	})
	if !errors.Is(err, application.ErrUnavailable) || strings.Contains(err.Error(), "private") {
		t.Fatalf("commit failure was not sanitized: %v", err)
	}
	if !conn.committed {
		t.Fatal("commit was not attempted")
	}
}

func TestTransactRollsBackWithoutRequiredPublication(t *testing.T) {
	conn := &testConnection{}
	db := sql.OpenDB(testConnector{conn})
	t.Cleanup(func() { _ = db.Close() })
	const contestID = "14116bdd-9bc4-442f-b71e-81e200f560d8"
	err := New(db, nil).Transact(context.Background(), contestID, func(tx application.Tx) error {
		return tx.PublishRegistration(domain.RegistrationPublication{ContestID: contestID})
	})
	if !errors.Is(err, application.ErrUnavailable) || !conn.rolledBack || conn.committed {
		t.Fatalf("missing publisher: error=%v rolledBack=%v committed=%v", err, conn.rolledBack, conn.committed)
	}
}

func TestWriteBodyRetainsOutcomeEvidenceNanoseconds(t *testing.T) {
	conn := &testConnection{}
	db := sql.OpenDB(testConnector{conn})
	t.Cleanup(func() { _ = db.Close() })
	const contestID = "14116bdd-9bc4-442f-b71e-81e200f560d8"
	err := New(db, nil).Transact(context.Background(), contestID, func(tx application.Tx) error {
		return tx.AppendOutcome("32d0a6f9-e2d7-4982-962d-2dc9b12d3b10", domain.Outcome{
			Revision: 1,
			Report: domain.OutcomeReport{
				RecordedAt: time.Date(2026, 12, 9, 3, 0, 0, 123456789, time.UTC),
			},
		})
	})
	if err != nil || !strings.Contains(conn.lastBody, "2026-12-09T03:00:00.123456789Z") {
		t.Fatalf("evidence lost precision or did not commit: %v, %q", err, conn.lastBody)
	}
}

type testConnector struct {
	conn *testConnection
}

func (c testConnector) Connect(context.Context) (driver.Conn, error) { return c.conn, nil }
func (c testConnector) Driver() driver.Driver                        { return c }

func (testConnector) Open(string) (driver.Conn, error) {
	return nil, errors.New("use Connect")
}

type testConnection struct {
	recovering, readOnly bool
	probeError           error
	probes               int
	locked               bool
	committed            bool
	rolledBack           bool
	commitError          error
	lastBody             string
}

func (*testConnection) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected Prepare")
}

func (*testConnection) Close() error { return nil }

func (*testConnection) Begin() (driver.Tx, error) {
	return nil, errors.New("unexpected legacy Begin")
}

func (c *testConnection) BeginTx(_ context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if opts.Isolation != driver.IsolationLevel(sql.LevelReadCommitted) {
		return nil, errors.New("expected READ COMMITTED")
	}
	return c, nil
}

func (c *testConnection) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if strings.Contains(query, "pg_advisory_xact_lock") {
		c.locked = true
	} else {
		c.lastBody, _ = args[len(args)-1].Value.(string)
	}
	return driver.RowsAffected(1), nil
}

func (c *testConnection) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if query == "SELECT pg_is_in_recovery(), current_setting('transaction_read_only')::boolean" {
		c.probes++
		if c.probeError != nil {
			return nil, c.probeError
		}
		return &primaryRows{conn: c}, nil
	}
	if !c.locked || query != "SELECT clock_timestamp()" {
		return nil, errors.New("expected post-lock wall clock query")
	}
	return &clockRows{}, nil
}

func (c *testConnection) Commit() error {
	c.committed = true
	return c.commitError
}

func (c *testConnection) Rollback() error {
	c.rolledBack = true
	return nil
}

type clockRows struct{ read bool }

func (*clockRows) Columns() []string { return []string{"clock_timestamp"} }
func (*clockRows) Close() error      { return nil }

func (r *clockRows) Next(values []driver.Value) error {
	if r.read {
		return io.EOF
	}
	r.read = true
	values[0] = time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)
	return nil
}

type primaryRows struct{ conn *testConnection }

func (*primaryRows) Columns() []string { return []string{"recovering", "read_only"} }
func (*primaryRows) Close() error      { return nil }
func (r *primaryRows) Next(values []driver.Value) error {
	if r.conn == nil {
		return io.EOF
	}
	values[0], values[1] = r.conn.recovering, r.conn.readOnly
	r.conn = nil
	return nil
}

func TestAuthorityRequiresWritablePrimary(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		recovering, readOnly bool
		probeError           error
		want                 error
	}{
		{"primary", false, false, nil, nil},
		{"standby", true, false, nil, application.ErrUnavailable},
		{"read_only", false, true, nil, application.ErrUnavailable},
		{"probe_failed", false, false, errors.New("private driver diagnostic"), application.ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			conn := &testConnection{}
			db := sql.OpenDB(testConnector{conn})
			defer db.Close()
			db.SetMaxOpenConns(1)
			// A successful startup probe cannot authorize a later OBSERVE.
			if err := VerifyWritablePrimary(ctx, db); err != nil {
				t.Fatal(err)
			}
			conn.recovering, conn.readOnly, conn.probeError = tc.recovering, tc.readOnly, tc.probeError
			observed := false
			err := New(db, nil).Transact(ctx, "14116bdd-9bc4-442f-b71e-81e200f560d8", func(application.Tx) error {
				observed = true
				return nil
			})
			wantCommit := tc.want == nil
			if err != tc.want || !conn.locked || conn.probes != 2 ||
				observed != wantCommit || conn.committed != wantCommit || conn.rolledBack != !wantCommit {
				t.Fatalf("transaction err=%v lock=%t probes=%d observed=%t committed=%t rolledBack=%t", err, conn.locked, conn.probes, observed, conn.committed, conn.rolledBack)
			}
			if err := VerifyWritablePrimary(ctx, db); err != tc.want {
				t.Fatalf("startup probe: %v", err)
			}
		})
	}
}
