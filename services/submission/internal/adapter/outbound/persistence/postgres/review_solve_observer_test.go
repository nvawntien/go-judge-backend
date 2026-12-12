package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	observation "go-judge-system/services/submission/internal/application/usecase/revieweligibility"
)

func solveRequest() observation.Request {
	return observation.Request{RequestID: "10000000-0000-4000-8000-000000000001", AuthorID: "20000000-0000-4000-8000-000000000001", ReviewID: "30000000-0000-4000-8000-000000000001", RevisionID: "40000000-0000-4000-8000-000000000001", Purpose: observation.Purpose}
}

func TestReviewSolveObserverUnavailableIsNotZero(t *testing.T) {
	for _, scenario := range []string{"valid-zero", "valid-seventeen", "invalid-problem", "storage-error"} {
		t.Run(scenario, func(t *testing.T) {
			r := solveRequest()
			at := time.Date(2026, 12, 11, 12, 0, 0, 987654321, time.UTC)
			queries := 0
			db := sql.OpenDB(&repositoryReadConnector{query: func(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
				queries++
				if query != reviewSolveObservationSQL || len(args) != 2 || args[0].Value != r.AuthorID || args[1].Value != "ACCEPTED" {
					t.Fatal("changed owning current-state query/binding")
				}
				if scenario == "storage-error" {
					return nil, errors.New("private database failure")
				}
				var count, invalid int64
				if scenario == "valid-seventeen" {
					count = 17
				}
				if scenario == "invalid-problem" {
					invalid = 1
				}
				return &repositoryReadRows{columns: []string{"count", "invalid", "observed_at"}, values: [][]driver.Value{{count, invalid, at}}}, nil
			}})
			t.Cleanup(func() { _ = db.Close() })
			got, err := NewReviewSolveObserver(db).Observe(context.Background(), r)
			if scenario == "storage-error" || scenario == "invalid-problem" {
				if err != observation.ErrUnavailable || got != (observation.Observation{}) {
					t.Fatal("uncertainty became a zero observation")
				}
			} else if err != nil || got.Request != r || got.ObservedAt != at || scenario == "valid-zero" && got.DistinctAccepted != 0 || scenario == "valid-seventeen" && got.DistinctAccepted != 17 {
				t.Fatalf("unexpected observation: %v", err)
			}
			if queries != 1 {
				t.Fatal("observation did not use exactly one statement")
			}
		})
	}
}
