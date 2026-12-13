package postgres

import (
	"context"
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/domain/accountstate"
	pg "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"regexp"
	"strings"
	"testing"
	"time"
)

func TestReviewAccountStateReader(t *testing.T) {
	for _, name := range []string{"eligible", "inactive", "suspended", "absent", "null_suspension", "source_error", "no_row", "extra_row", "zero_time"} {
		t.Run(name, func(t *testing.T) {
			conn, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = conn.Close() })
			db, err := gorm.Open(pg.New(pg.Config{Conn: conn}), &gorm.Config{Logger: logger.Discard, DisableAutomaticPing: true})
			if err != nil {
				t.Fatal(err)
			}
			reader, err := NewCurrentAccountStateReader(db)
			if err != nil {
				t.Fatal(err)
			}
			id := uuid.New()
			stamp := time.Date(2026, 12, 12, 0, 0, 0, 123456000, time.UTC)
			expected := mock.ExpectQuery("^" + regexp.QuoteMeta(strings.ReplaceAll(reviewAccountStateQuery, "?", "$1")) + "$").WithArgs(id)
			rows := sqlmock.NewRows([]string{"observed_at", "known", "active", "unsuspended"})
			switch name {
			case "source_error":
				expected.WillReturnError(errors.New("private account detail"))
			case "no_row":
				expected.WillReturnRows(rows)
			case "zero_time":
				expected.WillReturnRows(rows.AddRow(time.Time{}, true, true, true))
			default:
				rows.AddRow(stamp, name != "absent", name != "inactive", name != "suspended" && name != "null_suspension")
				if name == "extra_row" {
					rows.AddRow(stamp, true, true, true)
				}
				expected.WillReturnRows(rows)
			}
			state, at, err := reader.ObserveCurrentAccountState(t.Context(), id)
			failure := name == "source_error" || name == "no_row" || name == "extra_row" || name == "zero_time"
			if failure {
				if err != accountstate.ErrUnavailable || state != (accountstate.Current{}) || !at.IsZero() {
					t.Fatal("partial/source diagnostic escaped")
				}
			} else if err != nil || state.Visible() != (name == "eligible") || !at.Equal(stamp) {
				t.Fatal("invalid owning observation")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestReviewAccountStateReaderRejectsBeforeSQL(t *testing.T) {
	var reader *CurrentAccountStateReader
	if _, _, err := reader.ObserveCurrentAccountState(t.Context(), uuid.New()); err != accountstate.ErrUnavailable {
		t.Fatal(err)
	}
	if _, _, err := reader.ObserveCurrentAccountState(t.Context(), uuid.Nil); err != accountstate.ErrInvalidIdentity {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := reader.ObserveCurrentAccountState(ctx, uuid.New()); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
