package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"testing"

	"go-judge-system/pkg/outbox"
	shared "go-judge-system/pkg/outbox/postgres"
	"gorm.io/gorm"
)

type sharedBridgeConnector struct{ committed, rolledBack bool }
type sharedBridgeConn struct{ owner *sharedBridgeConnector }
type sharedBridgeDriver struct{}

func (c *sharedBridgeConnector) Connect(context.Context) (driver.Conn, error) {
	return &sharedBridgeConn{owner: c}, nil
}
func (*sharedBridgeConnector) Driver() driver.Driver { return sharedBridgeDriver{} }
func (sharedBridgeDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("use connector")
}
func (*sharedBridgeConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (*sharedBridgeConn) Close() error                { return nil }
func (c *sharedBridgeConn) Begin() (driver.Tx, error) { return c, nil }
func (c *sharedBridgeConn) Commit() error {
	c.owner.committed = true
	return nil
}
func (c *sharedBridgeConn) Rollback() error {
	c.owner.rolledBack = true
	return nil
}

func TestSubmissionPublicationFailurePoisonsExistingTransaction(t *testing.T) {
	connector := &sharedBridgeConnector{}
	primary := sql.OpenDB(connector)
	t.Cleanup(func() { _ = primary.Close() })
	g, err := gorm.Open(testDialector{pool: primary}, &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	registry, err := outbox.NewRegistry("test-only", []outbox.Mapping{{
		Producer: "submission", Kind: "test-only", Type: "test-only", Destination: "test-only",
		Lane: "test-only", Cohort: "test-only", KeyFormat: outbox.DecimalKey, Legacy: true,
		ValidateData: func(json.RawMessage) error { return nil },
	}})
	if err != nil {
		t.Fatal(err)
	}
	store, err := shared.New(primary, registry)
	if err != nil {
		t.Fatal(err)
	}
	err = NewTransactionManager(g).ExecuteInTx(context.Background(), func(ctx context.Context) error {
		original := ctx.Value(txKey{}).(*gorm.DB).Statement.ConnPool.(*sql.Tx)
		if original == nil {
			t.Fatal("existing owning SQL transaction missing")
		}
		// The real shared store rejects the empty publication before SQL. An
		// ignored failure must still roll back the caller's business transaction.
		if got := EnqueueSubmissionPublication(ctx, store, outbox.Prepared{}); got != outbox.ErrInvalid {
			t.Fatalf("invalid publication error: %v", got)
		}
		if got := EnqueueSubmissionPublication(ctx, nil, outbox.Prepared{}); got != outbox.ErrInvalid {
			t.Fatalf("earlier failure was lost: %v", got)
		}
		return nil
	})
	if !errors.Is(err, outbox.ErrInvalid) || connector.committed || !connector.rolledBack {
		t.Fatalf("publication failure committed: err=%v commit=%v rollback=%v", err, connector.committed, connector.rolledBack)
	}
}

func TestSubmissionPublicationRequiresManagedOwningTransaction(t *testing.T) {
	if err := EnqueueSubmissionPublication(context.Background(), nil, outbox.Prepared{}); err != outbox.ErrInvalid {
		t.Fatalf("missing transaction: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	ctx = context.WithValue(ctx, submissionPublicationFailureKey{}, &submissionPublicationFailure{})
	cancel()
	if err := EnqueueSubmissionPublication(ctx, nil, outbox.Prepared{}); err != context.Canceled {
		t.Fatalf("cancellation: %v", err)
	}
}

func TestSubmissionTransactionWithoutPublicationsStillCommits(t *testing.T) {
	connector := &sharedBridgeConnector{}
	primary := sql.OpenDB(connector)
	t.Cleanup(func() { _ = primary.Close() })
	g, err := gorm.Open(testDialector{pool: primary}, &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := NewTransactionManager(g).ExecuteInTx(context.Background(), func(context.Context) error { return nil }); err != nil || !connector.committed || connector.rolledBack {
		t.Fatalf("existing transaction behavior changed: %v", err)
	}
}
