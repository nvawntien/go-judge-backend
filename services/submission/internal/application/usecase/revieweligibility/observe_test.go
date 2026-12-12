package revieweligibility

import (
	"context"
	"errors"
	"testing"
	"time"
)

type readerFunc func(context.Context, Request) (Observation, error)

func (f readerFunc) Observe(ctx context.Context, r Request) (Observation, error) { return f(ctx, r) }
func testRequest() Request {
	return Request{RequestID: "10000000-0000-4000-8000-000000000001", AuthorID: "20000000-0000-4000-8000-000000000001", ReviewID: "30000000-0000-4000-8000-000000000001", RevisionID: "40000000-0000-4000-8000-000000000001", Purpose: Purpose}
}
func observed(r Request) Observation {
	return Observation{Request: r, DistinctAccepted: 17, ObservedAt: time.Date(2026, 12, 11, 12, 0, 0, 123456789, time.UTC)}
}

func TestSolveObservationPreservesBindingCountTimeAndBudget(t *testing.T) {
	r := testRequest()
	service := New(readerFunc(func(ctx context.Context, got Request) (Observation, error) {
		deadline, ok := ctx.Deadline()
		if got != r || !ok || time.Until(deadline) > 2*time.Second {
			t.Fatal("unbound or unbounded observation")
		}
		return observed(got), nil
	}))
	got, err := service.Execute(context.Background(), r)
	if err != nil || got != observed(r) {
		t.Fatalf("real count/native time changed: %v", err)
	}
}

func TestSolveObservationRejectsUntrustedDependencyEvidence(t *testing.T) {
	for _, scenario := range []string{"changed-binding", "negative-count", "missing-time", "private-error"} {
		t.Run(scenario, func(t *testing.T) {
			r := testRequest()
			service := New(readerFunc(func(context.Context, Request) (Observation, error) {
				o := observed(r)
				switch scenario {
				case "changed-binding":
					o.Request.RevisionID = r.ReviewID
				case "negative-count":
					o.DistinctAccepted = -1
				case "missing-time":
					o.ObservedAt = time.Time{}
				case "private-error":
					return o, errors.New("private dependency diagnostic")
				}
				return o, nil
			}))
			got, err := service.Execute(context.Background(), r)
			if err != ErrUnavailable || got != (Observation{}) {
				t.Fatalf("unsafe evidence or error escaped: %v", err)
			}
		})
	}
}

func TestSolveObservationRejectsInvalidInputBeforeIOAndLateSuccess(t *testing.T) {
	r := testRequest()
	called := false
	service := New(readerFunc(func(context.Context, Request) (Observation, error) {
		called = true
		return observed(r), nil
	}))
	bad := r
	bad.AuthorID = "unverified-author"
	bad.Purpose = "other"
	if _, err := service.Execute(context.Background(), bad); err != ErrInvalid || called {
		t.Fatal("invalid request reached owning storage")
	}
	for _, scenario := range []string{"before", "after-read"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if scenario == "before" {
				cancel()
			}
			s := New(readerFunc(func(context.Context, Request) (Observation, error) {
				if scenario == "before" {
					t.Fatal("cancelled call reached storage")
				}
				cancel()
				return observed(r), nil
			}))
			if got, err := s.Execute(ctx, r); err != context.Canceled || got != (Observation{}) {
				t.Fatal("cancelled call returned successful evidence")
			}
		})
	}
	if _, err := New(nil).Execute(context.Background(), r); err != ErrUnavailable {
		t.Fatal("missing authority became an observation")
	}
}
