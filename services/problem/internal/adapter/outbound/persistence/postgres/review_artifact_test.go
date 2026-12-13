package postgres

import (
	"context"
	"errors"
	"reflect"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"gorm.io/gorm"
)

func TestReviewArtifactRetentionIncludesFrozenHistory(t *testing.T) {
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r, err := NewReviewTestcaseReferences(db)
	if err != nil {
		t.Fatal(err)
	}
	// A single owning statement includes current and historical dataset objects,
	// even when the current pointer no longer references the historical revision.
	want := []string{"problems/1/testcases/v2.zip", "problems/1/testcases/v1.zip", "problems/2/testcases/v1.zip"}
	m.ExpectQuery(regexp.QuoteMeta(reviewArtifactReferences)).WillReturnRows(sqlmock.NewRows([]string{"key"}).AddRow(want[0]).AddRow(want[1]).AddRow(want[2]))
	got, err := r.ListAllZipObjectKeys(context.Background())
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("lost frozen reference: %v", err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestTestcaseCleanupAdoptsRetainedReferencesFailClosed(t *testing.T) {
	for _, mode := range []string{"legacy-schema", "review-schema", "partial-schema", "probe-failed"} {
		t.Run(mode, func(t *testing.T) {
			db, m, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			r := &testCaseRepository{db: &gorm.DB{Config: &gorm.Config{ConnPool: db}}}
			q := m.ExpectQuery(regexp.QuoteMeta(reviewArtifactSchemaSQL))
			if mode == "probe-failed" {
				q.WillReturnError(errors.New("private catalog failure"))
			} else {
				q.WillReturnRows(sqlmock.NewRows([]string{"present"}).AddRow(mode != "legacy-schema"))
				query := reviewArtifactReferences
				if mode == "legacy-schema" {
					query = `SELECT DISTINCT zip_object_key FROM public.test_cases`
				}
				q := m.ExpectQuery(regexp.QuoteMeta(query))
				if mode == "partial-schema" {
					q.WillReturnError(errors.New("private incomplete history schema"))
				} else {
					q.WillReturnRows(sqlmock.NewRows([]string{"key"}).AddRow("retained-dataset"))
				}
			}
			keys, err := r.ListAllZipObjectKeys(context.Background())
			if mode == "probe-failed" || mode == "partial-schema" {
				if keys != nil || err != reviewlifecycle.ErrUnavailable {
					t.Fatalf("unsafe fallback: %v", err)
				}
			} else if err != nil || len(keys) != 1 {
				t.Fatalf("reference read: %v", err)
			}
			if err := m.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestReviewArtifactRetentionNeverFallsBackOnMissingSchema(t *testing.T) {
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	r, _ := NewReviewTestcaseReferences(db)
	m.ExpectQuery(regexp.QuoteMeta(reviewArtifactReferences)).WillReturnError(errors.New("private missing lifecycle schema"))
	if keys, err := r.ListAllZipObjectKeys(context.Background()); err != reviewlifecycle.ErrUnavailable || keys != nil {
		t.Fatalf("unsafe partial reference set: %v", err)
	}
	m.ExpectQuery(regexp.QuoteMeta(reviewArtifactReferences)).WillReturnRows(sqlmock.NewRows([]string{"key"}).AddRow("current").AddRow("old").RowError(1, errors.New("private interrupted read")))
	if keys, err := r.ListAllZipObjectKeys(context.Background()); err != reviewlifecycle.ErrUnavailable || keys != nil {
		t.Fatalf("unsafe interrupted reference set: %v", err)
	}
	if err := m.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
