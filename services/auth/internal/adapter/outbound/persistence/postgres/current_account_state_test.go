package postgres

import (
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/domain/accountstate"
	pg "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestCurrentAccountStateReader(t *testing.T) {
	for _, name := range []string{"active", "suspended", "missing", "source_failure"} {
		t.Run(name, func(t *testing.T) {
			sqlDB, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = sqlDB.Close() })
			db, err := gorm.Open(pg.New(pg.Config{Conn: sqlDB}), &gorm.Config{Logger: logger.Discard, DisableAutomaticPing: true})
			if err != nil {
				t.Fatal(err)
			}
			r, err := NewCurrentAccountStateReader(db)
			if err != nil {
				t.Fatal(err)
			}
			id := uuid.New()
			expect := mock.ExpectQuery(`SELECT is_active IS TRUE AS active, is_suspended IS FALSE AS unsuspended`).WithArgs(id)
			rows := sqlmock.NewRows([]string{"active", "unsuspended"})
			switch name {
			case "source_failure":
				expect.WillReturnError(errors.New("private account evidence"))
			case "missing":
				expect.WillReturnRows(rows)
			default:
				expect.WillReturnRows(rows.AddRow(true, name == "active"))
			}
			state, err := r.ReadCurrentAccountState(t.Context(), id)
			if name == "source_failure" {
				if err != accountstate.ErrUnavailable || state != (accountstate.Current{}) {
					t.Fatal("raw error or private result escaped")
				}
			} else if err != nil || state.Visible() != (name == "active") || state.Known != (name != "missing") {
				t.Fatalf("wrong current state: %+v %v", state, err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
