package community

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type accountObservationFunc func(context.Context, outbound.ReviewAuthorityRequest) (outbound.ReviewAccountObservation, error)

func (f accountObservationFunc) ObserveAccount(ctx context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewAccountObservation, error) {
	return f(ctx, r)
}

type solveObservationFunc func(context.Context, outbound.ReviewAuthorityRequest) (outbound.ReviewSolveObservation, error)

func (f solveObservationFunc) ObserveSolves(ctx context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewSolveObservation, error) {
	return f(ctx, r)
}

func TestEligibilityAuthoritiesBindCanonicalOwnersAndEarliestExpiry(t *testing.T) {
	for _, kind := range []reviewlifecycle.Kind{reviewlifecycle.Problem, reviewlifecycle.Quiz} {
		t.Run(string(kind), func(t *testing.T) {
			actor, lookup, unit, _, _ := fixture(kind)
			actor.ID = lookup.review.AuthorID
			actor.Role = rbac.RoleUser
			requestID := uuid.NewString()
			now := unit.now
			expected := outbound.ReviewAuthorityRequest{RequestID: requestID, AuthorID: actor.ID, ReviewID: lookup.review.Binding.ReviewID, RevisionID: lookup.review.Binding.RevisionID, Purpose: outbound.ReviewAdmissionPurpose}
			accounts := accountObservationFunc(func(ctx context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewAccountObservation, error) {
				if r != expected {
					t.Fatal("wrong account identity", r)
				}
				if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 2*time.Second {
					t.Fatal("missing bounded call")
				}
				return outbound.ReviewAccountObservation{Request: r, Eligible: true, ObservedAt: now.Add(-2 * time.Second)}, nil
			})
			solves := solveObservationFunc(func(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewSolveObservation, error) {
				if r != expected {
					t.Fatal("wrong solve identity", r)
				}
				return outbound.ReviewSolveObservation{Request: r, DistinctAccepted: 5, ObservedAt: now.Add(-time.Second)}, nil
			})
			service := NewEligibilityAuthorities(lookup, accounts, solves, 5*time.Second, func() time.Time { return now }) // explicit test policy, no production acceptance
			evidence, err := service.Observe(context.Background(), actor, requestID, lookup.review.Binding.ReviewID)
			if err != nil || evidence.AuthorID != actor.ID || evidence.Binding != lookup.review.Binding || evidence.DistinctAccepted != 5 || !evidence.AccountEligible || !evidence.ValidUntil.Equal(now.Add(3*time.Second)) || !evidence.ObservedAt.Equal(now.Add(-time.Second)) {
				t.Fatal(evidence, err)
			}
			// Actual admission must recheck the returned expiry and locked reservation set.
			if err := CheckSubmissionEligibility(actor, lookup.review.Track, lookup.review.Binding, &evidence, nil, evidence.ValidUntil); !errors.Is(err, reviewlifecycle.ErrUnavailable) {
				t.Fatal("expired admission evidence", err)
			}
		})
	}
}

func TestEligibilityAuthoritiesFailClosedWithoutInventingDenial(t *testing.T) {
	cases := []struct {
		name                 string
		editAccount          func(*outbound.ReviewAccountObservation)
		editSolve            func(*outbound.ReviewSolveObservation)
		accountErr, solveErr error
		want                 error
	}{
		{name: "ineligible", editAccount: func(a *outbound.ReviewAccountObservation) { a.Eligible = false }, want: domain.ErrPermissionDenied},
		{name: "four solves", editSolve: func(s *outbound.ReviewSolveObservation) { s.DistinctAccepted = 4 }, want: domain.ErrPermissionDenied},
		{name: "zero solves", editSolve: func(s *outbound.ReviewSolveObservation) { s.DistinctAccepted = 0 }, want: domain.ErrPermissionDenied},
		{name: "negative corrupt count", editSolve: func(s *outbound.ReviewSolveObservation) { s.DistinctAccepted = -1 }, want: reviewlifecycle.ErrUnavailable},
		{name: "account outage", accountErr: errors.New("private driver data"), want: reviewlifecycle.ErrUnavailable},
		{name: "solve outage", solveErr: errors.New("private driver data"), want: reviewlifecycle.ErrUnavailable},
		{name: "wrong account", editAccount: func(a *outbound.ReviewAccountObservation) { a.Request.AuthorID = uuid.NewString() }, want: reviewlifecycle.ErrUnavailable},
		{name: "wrong solve revision", editSolve: func(s *outbound.ReviewSolveObservation) { s.Request.RevisionID = uuid.NewString() }, want: reviewlifecycle.ErrUnavailable},
		{name: "wrong purpose", editSolve: func(s *outbound.ReviewSolveObservation) { s.Request.Purpose = "other" }, want: reviewlifecycle.ErrUnavailable},
		{name: "missing observation", editAccount: func(a *outbound.ReviewAccountObservation) { a.ObservedAt = time.Time{} }, want: reviewlifecycle.ErrUnavailable},
		{name: "future observation", editSolve: func(s *outbound.ReviewSolveObservation) { s.ObservedAt = s.ObservedAt.Add(time.Second) }, want: reviewlifecycle.ErrUnavailable},
		{name: "expired observation", editAccount: func(a *outbound.ReviewAccountObservation) { a.ObservedAt = a.ObservedAt.Add(-5 * time.Second) }, want: reviewlifecycle.ErrUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actor, lookup, unit, _, _ := fixture(reviewlifecycle.Quiz)
			actor.ID = lookup.review.AuthorID
			accounts := accountObservationFunc(func(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewAccountObservation, error) {
				a := outbound.ReviewAccountObservation{Request: r, Eligible: true, ObservedAt: unit.now}
				if tc.editAccount != nil {
					tc.editAccount(&a)
				}
				return a, tc.accountErr
			})
			solves := solveObservationFunc(func(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewSolveObservation, error) {
				s := outbound.ReviewSolveObservation{Request: r, DistinctAccepted: 5, ObservedAt: unit.now}
				if tc.editSolve != nil {
					tc.editSolve(&s)
				}
				return s, tc.solveErr
			})
			u := NewEligibilityAuthorities(lookup, accounts, solves, 5*time.Second, func() time.Time { return unit.now })
			evidence, err := u.Observe(context.Background(), actor, uuid.NewString(), lookup.review.Binding.ReviewID)
			if !errors.Is(err, tc.want) || evidence != (EligibilityEvidence{}) {
				t.Fatal(evidence, err)
			}
		})
	}
}
func TestEligibilityAuthoritiesCheckOwnershipAndReadinessBeforeCalls(t *testing.T) {
	for _, scenario := range []string{"foreign author", "deleted", "bad frozen binding", "premium even staff", "unsupported role", "missing policy", "missing accounts", "missing solves", "missing lookup", "canceled"} {
		t.Run(scenario, func(t *testing.T) {
			actor, lookup, unit, _, _ := fixture(reviewlifecycle.Quiz)
			actor.ID = lookup.review.AuthorID
			accountCalls, solveCalls := 0, 0
			accounts := accountObservationFunc(func(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewAccountObservation, error) {
				accountCalls++
				return outbound.ReviewAccountObservation{Request: r, Eligible: true, ObservedAt: unit.now}, nil
			})
			solves := solveObservationFunc(func(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewSolveObservation, error) {
				solveCalls++
				return outbound.ReviewSolveObservation{Request: r, DistinctAccepted: 5, ObservedAt: unit.now}, nil
			})
			u := NewEligibilityAuthorities(lookup, accounts, solves, 5*time.Second, func() time.Time { return unit.now })
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			switch scenario {
			case "foreign author":
				actor.ID = uuid.NewString()
			case "deleted":
				lookup.review.Deleted = true
			case "bad frozen binding":
				lookup.review.Binding.ValidatorRevision = "other"
			case "premium even staff":
				lookup.review.Track = contenttrack.BeyondLeetcode
				actor.Role = rbac.RoleAdmin
				actor.PremiumUntil = unit.now.Add(time.Hour)
			case "unsupported role":
				actor.Role = "owner"
			case "missing policy":
				u.lifetime = 0
			case "missing accounts":
				u.accounts = nil
			case "missing solves":
				u.solves = nil
			case "missing lookup":
				u.lookup = nil
			case "canceled":
				cancel()
			}
			evidence, err := u.Observe(ctx, actor, uuid.NewString(), lookup.review.Binding.ReviewID)
			if err == nil || evidence != (EligibilityEvidence{}) || accountCalls != 0 || solveCalls != 0 {
				t.Fatal(evidence, err, accountCalls, solveCalls)
			}
		})
	}
}
func TestEligibilityAuthoritiesRecheckExpiryAndCancellationAfterOwnerCalls(t *testing.T) {
	for _, scenario := range []string{"expired while solving", "account ignores cancel", "solve ignores cancel"} {
		t.Run(scenario, func(t *testing.T) {
			actor, lookup, unit, _, _ := fixture(reviewlifecycle.Quiz)
			actor.ID = lookup.review.AuthorID
			now := unit.now
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			accounts := accountObservationFunc(func(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewAccountObservation, error) {
				if scenario == "account ignores cancel" {
					cancel()
				}
				return outbound.ReviewAccountObservation{Request: r, Eligible: true, ObservedAt: unit.now}, nil
			})
			solves := solveObservationFunc(func(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewSolveObservation, error) {
				if scenario == "expired while solving" {
					now = unit.now.Add(5 * time.Second)
				} else {
					cancel()
				}
				return outbound.ReviewSolveObservation{Request: r, DistinctAccepted: 5, ObservedAt: unit.now}, nil
			})
			u := NewEligibilityAuthorities(lookup, accounts, solves, 5*time.Second, func() time.Time { return now })
			evidence, err := u.Observe(ctx, actor, uuid.NewString(), lookup.review.Binding.ReviewID)
			if err == nil || evidence != (EligibilityEvidence{}) {
				t.Fatal(evidence, err)
			}
		})
	}
}
