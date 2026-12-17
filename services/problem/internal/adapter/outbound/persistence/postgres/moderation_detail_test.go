package postgres

import (
	"context"
	"database/sql"
	"errors"
	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/services/problem/internal/domain/moderationdetail"
	"regexp"
	"testing"
	"time"
)

const historyReview = "11111111-1111-4111-8111-111111111111"
const historyDecision = "22222222-2222-4222-8222-222222222222"

func historyColumns() []string {
	return []string{"review", "decision", "content", "revision", "kind", "subject", "type", "category", "reason", "comment", "at", "author", "track", "hidden", "deleted", "binding"}
}
func historyRows(kind string, deleted bool, binding interface{}) *sqlmock.Rows {
	subject := "9223372036854775807"
	if kind == "quiz" {
		subject = "77777777-7777-4777-8777-777777777777"
	}
	return sqlmock.NewRows(historyColumns()).AddRow(historyReview, historyDecision, "33333333-3333-4333-8333-333333333333", "44444444-4444-4444-8444-444444444444", kind, subject, "rejected", "quality", "private reason", nil, time.Date(2026, 12, 10, 2, 0, 0, 123, time.UTC), "55555555-5555-4555-8555-555555555555", "dsa", true, deleted, binding)
}
func TestModerationDetailConsistentHistoricalRead(t *testing.T) {
	for _, kind := range []string{"problem", "quiz"} {
		t.Run(kind, func(t *testing.T) {
			db, m, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			m.ExpectQuery(regexp.QuoteMeta(moderationDetailReadSQL)).WithArgs(historyReview, historyDecision).WillReturnRows(historyRows(kind, false, true))
			r, err := NewModerationDetailRepository(db).Read(context.Background(), historyReview, historyDecision)
			if err != nil || r.Kind != kind || r.Reason == nil || *r.Reason != "private reason" || r.Comment != nil || !r.Hidden {
				t.Fatalf("history: %v", err)
			}
			if err = m.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestModerationDetailStorageFailuresAreSafe(t *testing.T) {
	for _, scenario := range []string{"missing", "driver", "deleted", "mismatch", "nullbinding", "scan"} {
		t.Run(scenario, func(t *testing.T) {
			db, m, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			query := m.ExpectQuery(regexp.QuoteMeta(moderationDetailReadSQL)).WithArgs(historyReview, historyDecision)
			want := moderationdetail.ErrUnavailable
			switch scenario {
			case "missing":
				query.WillReturnError(sql.ErrNoRows)
				want = moderationdetail.ErrNotFound
			case "driver":
				query.WillReturnError(errors.New("private reason SQL diagnostics"))
			case "deleted":
				query.WillReturnRows(historyRows("quiz", true, true))
				want = moderationdetail.ErrNotFound
			case "mismatch":
				query.WillReturnRows(historyRows("problem", false, false))
			case "nullbinding":
				query.WillReturnRows(historyRows("problem", false, nil))
			case "scan":
				query.WillReturnRows(sqlmock.NewRows([]string{"bad"}).AddRow("private"))
			}
			got, err := NewModerationDetailRepository(db).Read(context.Background(), historyReview, historyDecision)
			if err != want || got.Reason != nil {
				t.Fatalf("error or disclosure: %v", err)
			}
			if err = m.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestModerationDetailReadValidationAndCancellation(t *testing.T) {
	p := NewModerationDetailRepository(nil)
	if _, err := p.Read(context.Background(), historyReview, historyDecision); err != moderationdetail.ErrUnavailable {
		t.Fatalf("nil primary %v", err)
	}
	if _, err := p.Read(context.Background(), "bad", historyDecision); err != moderationdetail.ErrInvalid {
		t.Fatalf("invalid %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Read(ctx, historyReview, historyDecision); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel %v", err)
	}
}
