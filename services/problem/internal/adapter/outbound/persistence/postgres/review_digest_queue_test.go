package postgres

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	digest "go-judge-system/services/problem/internal/domain/reviewdigest"
)

func TestReviewQueueAuditCannotReturnPartialOrFabricatedZero(t *testing.T) {
	for _, name := range []string{"violations", "missing-quiz-count", "negative", "empty-complete"} {
		t.Run(name, func(t *testing.T) {
			db, m, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			m.ExpectBegin()
			tx, err := db.Begin()
			if err != nil {
				t.Fatal(err)
			}
			var problems, quizzes any = int64(0), int64(0)
			violations := int64(0)
			switch name {
			case "violations":
				violations = 1
				problems = nil
				quizzes = nil
			case "missing-quiz-count":
				quizzes = nil
			case "negative":
				problems = int64(-1)
			}
			m.ExpectQuery(regexp.QuoteMeta(reviewLifecycleQueueSQL)).WillReturnRows(sqlmock.NewRows([]string{"audit", "problems", "quizzes", "started_s", "started_n", "observed_s", "observed_n", "mvcc"}).AddRow(violations, problems, quizzes, 1, 0, 1, 1000, "1:2:"))
			got, err := observeReviewLifecycleQueue(context.Background(), tx, digest.Binding{})
			if name == "empty-complete" {
				if err != nil || got.ProblemCount != 0 || got.QuizCount != 0 {
					t.Fatal(err)
				}
			} else if !errors.Is(err, digest.ErrUnavailable) {
				t.Fatalf("malformed audit succeeded: %v", err)
			}
			m.ExpectRollback()
			_ = tx.Rollback()
			if err := m.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
