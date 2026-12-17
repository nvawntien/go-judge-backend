package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/services/auth/internal/domain/analytics"
	pg "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestKPISourceReaderBoundedAggregate(t *testing.T) {
	for _, failure := range []bool{false, true} {
		t.Run(map[bool]string{false: "counts", true: "sanitized_failure"}[failure], func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = sqlDB.Close() })
			db, err := gorm.Open(pg.New(pg.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Discard, DisableAutomaticPing: true})
			if err != nil {
				t.Fatal(err)
			}
			r, err := NewKPISourceReader(db)
			if err != nil {
				t.Fatal(err)
			}
			interval, _ := analytics.MonthInterval("2026-11", time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC))
			// SQL-mock validates one call and the four boundary arguments. Actual
			// PostgreSQL semantic acceptance is separate from this adapter test.
			expect := mock.ExpectQuery(`WITH first_checkouts AS`).WithArgs(interval.Start, interval.EndExclusive, interval.Start, interval.EndExclusive)
			if failure {
				expect.WillReturnError(errors.New("sensitive mailbox/database marker"))
			} else {
				expect.WillReturnRows(sqlmock.NewRows([]string{"accounts_created", "first_qualifying_mock_checkouts"}).AddRow(8, 2))
			}
			got, err := r.ReadKPICounts(t.Context(), interval)
			if failure {
				if err != analytics.ErrUnavailable || got != (analytics.Counts{}) {
					t.Fatal("raw error or invented counts escaped")
				}
			} else if err != nil || got.AccountsCreated != 8 || got.FirstQualifyingMockCheckouts != 2 {
				t.Fatalf("wrong observations: %+v %v", got, err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err := r.ReadKPICounts(ctx, interval); !errors.Is(err, context.Canceled) {
				t.Fatal("canceled source query not rejected")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
