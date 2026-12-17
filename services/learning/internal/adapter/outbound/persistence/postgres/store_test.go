package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"

	"go-judge-system/services/learning/internal/application/port/outbound"
)

// Driver fault probe for failures that cannot reliably be induced by
// disconnecting a live server at Commit. Real port behavior is tested on PG.
type faultProbe struct {
	beginErr, lockErr, commitErr error
	commits, rollbacks, locks    int
}
type probeConnector struct{ probe *faultProbe }

func (c probeConnector) Connect(context.Context) (driver.Conn, error) {
	return &probeConnection{c.probe}, nil
}
func (c probeConnector) Driver() driver.Driver { return probeDriver{c.probe} }

type probeDriver struct{ probe *faultProbe }

func (d probeDriver) Open(string) (driver.Conn, error) { return &probeConnection{d.probe}, nil }

type probeConnection struct{ probe *faultProbe }

func (c *probeConnection) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (c *probeConnection) Close() error { return nil }
func (c *probeConnection) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}
func (c *probeConnection) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	if c.probe.beginErr != nil {
		return nil, c.probe.beginErr
	}
	return &probeTransaction{c.probe}, nil
}
func (c *probeConnection) ExecContext(context.Context, string, []driver.NamedValue) (driver.Result, error) {
	c.probe.locks++
	return driver.RowsAffected(0), c.probe.lockErr
}

type probeTransaction struct{ probe *faultProbe }

func (t *probeTransaction) Commit() error   { t.probe.commits++; return t.probe.commitErr }
func (t *probeTransaction) Rollback() error { t.probe.rollbacks++; return nil }

func TestTransactionErrorsPropagateWithoutCallbackReplay(t *testing.T) {
	sentinel := errors.New("injected failure")
	for _, name := range []string{"begin", "lock", "callback", "commit"} {
		t.Run(name, func(t *testing.T) {
			probe := &faultProbe{}
			switch name {
			case "begin":
				probe.beginErr = sentinel
			case "lock":
				probe.lockErr = sentinel
			case "commit":
				probe.commitErr = sentinel
			}
			db := sql.OpenDB(probeConnector{probe})
			defer db.Close()
			calls := 0
			err := NewLearningRepository(db).Transact(context.Background(), func(outbound.LearningTx) error {
				calls++
				if name == "callback" {
					return sentinel
				}
				return nil
			})
			if !errors.Is(err, sentinel) {
				t.Fatalf("failure not preserved: %v", err)
			}
			expected := 1
			if name == "begin" || name == "lock" {
				expected = 0
			}
			if calls != expected {
				t.Fatalf("callback ran %d times", calls)
			}
			if name == "callback" || name == "lock" {
				if probe.rollbacks != 1 || probe.commits != 0 {
					t.Fatal("failed transaction not rolled back")
				}
			}
			if name == "commit" && probe.commits != 1 {
				t.Fatal("commit was not attempted exactly once")
			}
		})
	}
}
func TestCancelledContextDoesNotBeginCallback(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	probe := &faultProbe{}
	db := sql.OpenDB(probeConnector{probe})
	defer db.Close()
	err := NewLearningRepository(db).Transact(ctx, func(outbound.LearningTx) error { t.Fatal("cancelled callback ran"); return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel error lost: %v", err)
	}
}
