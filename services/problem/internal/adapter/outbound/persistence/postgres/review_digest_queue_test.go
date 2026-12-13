package postgres

import (
	"context"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/pkg/schema"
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

func TestReviewDigestRuntimeRequiresLifecycleAndScopedGrants(t *testing.T) {
	for _, tc := range []struct {
		name              string
		community, grants bool
	}{
		{"lifecycle unavailable", false, true},
		{"incomplete or broad grants", true, false},
		{"validated", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, m, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			m.ExpectQuery("SELECT current_database").WillReturnRows(sqlmock.NewRows([]string{"database", "version", "applied"}).AddRow("problem_db", schema.ProblemVersion, true))
			m.ExpectQuery(regexp.QuoteMeta(communityRuntimeCatalogSQL)).WillReturnRows(sqlmock.NewRows([]string{"valid"}).AddRow(tc.community))
			if tc.community {
				m.ExpectQuery(regexp.QuoteMeta(reviewDigestRuntimeSQL)).WillReturnRows(sqlmock.NewRows([]string{"valid"}).AddRow(tc.grants))
			}
			if err := VerifyReviewDigestRuntimeSchema(t.Context(), db); (err == nil) != (tc.community && tc.grants) {
				t.Fatalf("incorrect startup result: %v", err)
			}
			if err := m.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestReviewDigestMissingCensusCannotFreezeZero(t *testing.T) {
	original, m, clock := reviewDigestMock(t)
	repo := NewAuditedReviewDigestRepository(original.db, clock)
	binding := reviewDigestTestBinding()
	reviewDigestExpectBind(m, binding, clock.at, "prepared", nil)
	m.ExpectBegin()
	reviewDigestExpectRead(m, binding, "prepared", nil)
	reviewDigestExpectNow(m, clock.at)
	// An uncovered source row yields a violation and nulls for both counts.
	// The request stays prepared, without a frozen zero or partial population.
	m.ExpectQuery(regexp.QuoteMeta(reviewLifecycleQueueSQL)).WillReturnRows(sqlmock.NewRows([]string{"audit", "problems", "quizzes", "started_s", "started_n", "observed_s", "observed_n", "mvcc"}).AddRow(1, nil, nil, clock.at.Unix(), 0, clock.at.Unix(), 0, "1:2:"))
	m.ExpectRollback()
	got, err := repo.GetOrCreate(t.Context(), binding)
	if !errors.Is(err, digest.ErrUnavailable) || got != (digest.Snapshot{}) {
		t.Fatal("absence of authoritative coverage returned a snapshot")
	}
}
