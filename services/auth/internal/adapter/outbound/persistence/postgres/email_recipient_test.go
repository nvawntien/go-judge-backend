package postgres

import (
	"bytes"
	"context"
	"errors"
	"log"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/application/usecase/recipient"
	d "go-judge-system/services/auth/internal/domain/emailrecipient"
	gormpg "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func emailRecipientSQLFixture(t *testing.T) (*EmailRecipientReader, sqlmock.Sqlmock, *gorm.DB, *bytes.Buffer) {
	t.Helper()
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	buffer := new(bytes.Buffer)
	publicLogger := logger.New(log.New(buffer, "", 0), logger.Config{LogLevel: logger.Info})
	g, err := gorm.Open(gormpg.New(gormpg.Config{Conn: db}), &gorm.Config{Logger: publicLogger})
	if err != nil {
		t.Fatal(err)
	}
	reader, err := NewEmailRecipientReader(g)
	if err != nil {
		t.Fatal(err)
	}
	if g.Config.Logger != publicLogger {
		t.Fatal("public Auth SQL logger changed")
	}
	buffer.Reset()
	t.Cleanup(func() {
		if err := m.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	return reader, m, g, buffer
}
func expectEmailRecipientQuery(m sqlmock.Sqlmock, id uuid.UUID) *sqlmock.ExpectedQuery {
	return m.ExpectQuery(regexp.QuoteMeta(strings.Replace(emailRecipientQuery, "?", "$1", 1))).WithArgs(id)
}
func TestAuthEmailRecipientOneOwningReadAndNoPublicLoggerChange(t *testing.T) {
	r, m, g, logs := emailRecipientSQLFixture(t)
	id := uuid.New()
	expectEmailRecipientQuery(m, id).WillReturnRows(sqlmock.NewRows([]string{"active", "unsuspended", "mailbox"}).AddRow(true, true, "Mixed.Case@example.invalid"))
	a, err := r.LookupEmailRecipient(context.Background(), id)
	if err != nil || !a.Active || !a.Unsuspended || a.Mailbox != "Mixed.Case@example.invalid" {
		t.Fatal("narrow owning projection differs", err)
	}
	if logs.Len() != 0 || r.db.Config.Logger == g.Config.Logger {
		t.Fatal("private query used/mutated public logging")
	}
}
func TestAuthEmailRecipientMissingInactiveAndSuspendedNeverReturnAddress(t *testing.T) {
	for _, tc := range []struct {
		name                string
		active, unsuspended bool
		found               bool
	}{{"missing", false, false, false}, {"inactive", false, true, true}, {"suspended", true, false, true}, {"both", false, false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			r, m, _, _ := emailRecipientSQLFixture(t)
			id := uuid.New()
			rows := sqlmock.NewRows([]string{"active", "unsuspended", "mailbox"})
			if tc.found {
				rows.AddRow(tc.active, tc.unsuspended, "private-stored@example.invalid")
			}
			expectEmailRecipientQuery(m, id).WillReturnRows(rows)
			a, err := r.LookupEmailRecipient(context.Background(), id)
			if err != nil || a.Mailbox != "" {
				t.Fatal("ineligible mailbox crossed owning port")
			}
			result, err := d.ResolveAccount(a)
			if err != nil || result != (d.Result{}) {
				t.Fatal("owning ineligible variants distinguishable")
			}
		})
	}
}
func TestAuthEmailRecipientSQLRequiresExplicitEligibilityAndLimitsColumns(t *testing.T) {
	// These are security-relevant query boundaries, not a simulated PostgreSQL PASS.
	for _, predicate := range []string{"is_active IS TRUE", "is_suspended IS FALSE", "CASE WHEN", "THEN email ELSE NULL END", "FROM users WHERE id = ? LIMIT 1"} {
		if !strings.Contains(emailRecipientQuery, predicate) {
			t.Fatal("owning eligibility/projection weakened")
		}
	}
	for _, unneeded := range []string{"SELECT *", "password", "full_name", "role", "JOIN", "INSERT", "UPDATE", "DELETE", "email_verified"} {
		if strings.Contains(emailRecipientQuery, unneeded) {
			t.Fatal("unexpected fields/write/verification state")
		}
	}
}
func TestAuthEmailRecipientStoredMalformedAndNullMailboxFailClosed(t *testing.T) {
	for _, mailbox := range []any{nil, "Name <private@example.invalid>", "private@example.invalid\r\nBcc: other@example.invalid"} {
		r, m, _, _ := emailRecipientSQLFixture(t)
		id := uuid.New()
		expectEmailRecipientQuery(m, id).WillReturnRows(sqlmock.NewRows([]string{"active", "unsuspended", "mailbox"}).AddRow(true, true, mailbox))
		u, err := recipient.NewGetEmailRecipient(r)
		if err != nil {
			t.Fatal(err)
		}
		result, err := u.Execute(context.Background(), id.String())
		if !errors.Is(err, d.ErrUnavailable) || result.Eligible() || result.Address() != "" {
			t.Fatal("stored malformed mailbox became eligible")
		}
	}
}
func TestAuthEmailRecipientSQLFailureHasNoPrivateCauseOrSQLLog(t *testing.T) {
	r, m, _, logs := emailRecipientSQLFixture(t)
	id := uuid.New()
	expectEmailRecipientQuery(m, id).WillReturnError(errors.New("private-stored@example.invalid secret-database-marker"))
	a, err := r.LookupEmailRecipient(context.Background(), id)
	if !errors.Is(err, d.ErrUnavailable) || a != (d.Account{}) || errors.Unwrap(err) != nil || logs.Len() != 0 || strings.Contains(err.Error(), "private-stored") {
		t.Fatal("private database diagnostic exposed")
	}
}
func TestAuthEmailRecipientCancelledInvalidAndNilDoNotQuery(t *testing.T) {
	r, _, _, _ := emailRecipientSQLFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.LookupEmailRecipient(ctx, uuid.New()); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled lookup admitted")
	}
	if _, err := r.LookupEmailRecipient(context.Background(), uuid.Nil); !errors.Is(err, d.ErrInvalid) {
		t.Fatal("nil identity admitted")
	}
	expired, stop := context.WithDeadline(context.Background(), time.Unix(1, 0))
	defer stop()
	if _, err := r.LookupEmailRecipient(expired, uuid.New()); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("expired owning query admitted")
	}
	if _, err := NewEmailRecipientReader(nil); !errors.Is(err, d.ErrUnavailable) {
		t.Fatal("nil pool accepted")
	}
	var absent *EmailRecipientReader
	if _, err := absent.LookupEmailRecipient(context.Background(), uuid.New()); !errors.Is(err, d.ErrUnavailable) {
		t.Fatal("nil repository accepted")
	}
}
