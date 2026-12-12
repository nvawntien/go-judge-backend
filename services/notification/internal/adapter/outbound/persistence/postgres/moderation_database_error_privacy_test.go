package postgres

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"go-judge-system/services/notification/internal/domain"
)

// Database diagnostics can contain row values even when the notification itself
// stores only controlled references. They must not escape through returned
// errors, including their inspectable causes.
func TestModerationDatabaseDiagnosticsStayPrivate(t *testing.T) {
	private := []string{
		"synthetic-private-comment", "synthetic-private-diagnostic",
		"synthetic-private-address@example.invalid", "synthetic-private-premium",
		"synthetic-private-row", "synthetic-private-constraint",
	}
	for _, stage := range []struct {
		name string
		call int
	}{{"inbox insert", 1}, {"version increment", 2}} {
		for _, wrapped := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/wrapped=%t", stage.name, wrapped), func(t *testing.T) {
				diagnostic := &pgconn.PgError{
					Severity: "ERROR", Code: "23514",
					Message: private[0], Detail: private[1], Hint: private[2],
					Where: private[3], InternalQuery: private[4], ConstraintName: private[5],
				}
				var injected error = diagnostic
				if wrapped {
					injected = fmt.Errorf("database execution failed: %w", diagnostic)
				}
				tx := &moderationPrivateFailureTx{failAt: stage.call, failure: injected}
				writer, effect := moderationWriteFixture()
				err := writer.WriteSQL(context.Background(), tx, effect)
				if !errors.Is(err, domain.ErrUnavailable) || tx.calls != stage.call {
					t.Fatal("database failure lost unavailable mapping or continued writing")
				}
				var exposed *pgconn.PgError
				if errors.As(err, &exposed) || errors.Is(err, injected) {
					t.Fatal("returned error retained private database diagnostics")
				}

				// Exercise serialization of the actual returned error. This is a
				// local sink, not acceptance of a production log/metric exporter.
				var output bytes.Buffer
				slog.New(slog.NewJSONHandler(&output, nil)).Error("moderation write failed", "error", err)
				rendered := fmt.Sprintf("%v\n%+v\n%s", err, err, output.String())
				for _, value := range private {
					if strings.Contains(rendered, value) {
						t.Fatal("returned or serialized error exposed a private value")
					}
				}
			})
		}
	}
}

type moderationPrivateFailureTx struct {
	pgx.Tx  // Only Exec is allowed; the owning transaction controls its lifecycle.
	calls   int
	failAt  int
	failure error
}

func (tx *moderationPrivateFailureTx) Exec(_ context.Context, _ string, _ ...any) (pgconn.CommandTag, error) {
	tx.calls++
	if tx.calls == tx.failAt {
		return pgconn.CommandTag{}, tx.failure
	}
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}
