package community

import (
	"context"
	"encoding/json"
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

const testAdmissionPolicy = "fixture-observation-v1" // Test policy, not production acceptance.
func admissionEvidenceFixture(t *testing.T) (AdmissionEvidence, Actor, Review, time.Time) {
	t.Helper()
	actor, lookup, unit, _, _ := fixture(reviewlifecycle.Quiz)
	actor.ID = lookup.review.AuthorID
	calls := 0
	accounts := accountObservationFunc(func(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewAccountObservation, error) {
		calls++
		return outbound.ReviewAccountObservation{Request: r, Eligible: true, ObservedAt: unit.now.Add(-2 * time.Second)}, nil
	})
	solves := solveObservationFunc(func(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewSolveObservation, error) {
		calls++
		return outbound.ReviewSolveObservation{Request: r, DistinctAccepted: 5, ObservedAt: unit.now.Add(-time.Second)}, nil
	})
	service := NewEligibilityAuthorities(lookup, accounts, solves, 5*time.Second, func() time.Time { return unit.now })
	record, err := service.ObserveAdmission(context.Background(), actor, uuid.NewString(), lookup.review.Binding.ReviewID, testAdmissionPolicy)
	if err != nil || calls != 2 {
		t.Fatal(record, err, calls)
	}
	return record, actor, lookup.review, unit.now
}
func TestAdmissionEvidenceRetainsOriginalOwnerObservationsAndPolicy(t *testing.T) {
	record, actor, current, now := admissionEvidenceFixture(t)
	if record.Request != record.Account.Request || record.Request != record.Solves.Request || !record.Account.ObservedAt.Equal(now.Add(-2*time.Second)) || !record.Solves.ObservedAt.Equal(now.Add(-time.Second)) || record.Solves.DistinctAccepted != 5 || !record.Eligibility.ValidUntil.Equal(now.Add(3*time.Second)) || record.PolicyRevision != testAdmissionPolicy {
		t.Fatal(record)
	}
	// A persistence owner can retain/restore original precision without new reads.
	raw, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	var restored AdmissionEvidence
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	if err = restored.Recheck(actor, record.Request.RequestID, current, testAdmissionPolicy, 5*time.Second, nil, now); err != nil {
		t.Fatal(err)
	}
	if restored.Account.ObservedAt.Nanosecond() != record.Account.ObservedAt.Nanosecond() {
		t.Fatal("observation precision lost")
	}
	if err = restored.Recheck(actor, record.Request.RequestID, current, testAdmissionPolicy, 5*time.Second, nil, record.Eligibility.ValidUntil); !errors.Is(err, reviewlifecycle.ErrUnavailable) {
		t.Fatal("evidence expired under locks", err)
	}
}
func TestAdmissionEvidenceRejectsAlteredBindingPolicyAndOwnerFacts(t *testing.T) {
	cases := []struct {
		name string
		edit func(*AdmissionEvidence, *Review, *string)
		want error
	}{
		{"other command request", func(_ *AdmissionEvidence, _ *Review, request *string) { *request = uuid.NewString() }, reviewlifecycle.ErrUnavailable},
		{"replaced frozen revision", func(_ *AdmissionEvidence, r *Review, _ *string) { r.Binding.RevisionID = uuid.NewString() }, reviewlifecycle.ErrConflict},
		{"other owner", func(_ *AdmissionEvidence, r *Review, _ *string) { r.AuthorID = uuid.NewString() }, domain.ErrPermissionDenied},
		{"deleted", func(_ *AdmissionEvidence, r *Review, _ *string) { r.Deleted = true }, domain.ErrProblemNotFound},
		{"track changed under lock", func(_ *AdmissionEvidence, r *Review, _ *string) { r.Track = contenttrack.BeyondLeetcode }, reviewlifecycle.ErrConflict},
		{"policy changed", func(e *AdmissionEvidence, _ *Review, _ *string) { e.PolicyRevision = "unaccepted" }, reviewlifecycle.ErrUnavailable},
		{"lifetime changed", func(e *AdmissionEvidence, _ *Review, _ *string) { e.Lifetime = time.Hour }, reviewlifecycle.ErrUnavailable},
		{"owner response swapped", func(e *AdmissionEvidence, _ *Review, _ *string) { e.Account.Request.AuthorID = uuid.NewString() }, reviewlifecycle.ErrUnavailable},
		{"timestamp changed", func(e *AdmissionEvidence, _ *Review, _ *string) {
			e.Account.ObservedAt = e.Account.ObservedAt.Add(time.Hour)
		}, reviewlifecycle.ErrUnavailable},
		{"extended aggregate expiry", func(e *AdmissionEvidence, _ *Review, _ *string) {
			e.Eligibility.ValidUntil = e.Eligibility.ValidUntil.Add(time.Hour)
		}, reviewlifecycle.ErrUnavailable},
		{"count changed", func(e *AdmissionEvidence, _ *Review, _ *string) { e.Solves.DistinctAccepted = 50 }, reviewlifecycle.ErrUnavailable},
		{"account fact changed", func(e *AdmissionEvidence, _ *Review, _ *string) { e.Account.Eligible = false }, reviewlifecycle.ErrUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, a, r, now := admissionEvidenceFixture(t)
			id := e.Request.RequestID
			tc.edit(&e, &r, &id)
			if err := e.Recheck(a, id, r, testAdmissionPolicy, 5*time.Second, nil, now); !errors.Is(err, tc.want) {
				t.Fatal(err)
			}
		})
	}
}
func TestAdmissionEvidenceRechecksCompleteReservationLimit(t *testing.T) {
	e, a, r, now := admissionEvidenceFixture(t)
	reservations := make([]reviewlifecycle.Reservation, 3)
	for i := range reservations {
		b := r.Binding
		b.ContentID = uuid.NewString()
		b.ReviewID = uuid.NewString()
		b.RevisionID = uuid.NewString()
		reservations[i] = reviewlifecycle.Reservation{AuthorID: a.ID, Binding: b, State: reviewlifecycle.Pending}
	}
	if err := e.Recheck(a, e.Request.RequestID, r, testAdmissionPolicy, 5*time.Second, reservations, now); !errors.Is(err, reviewlifecycle.ErrLimit) {
		t.Fatal("fourth live review admitted", err)
	}
	reservations[0].Binding = r.Binding
	if err := e.Recheck(a, e.Request.RequestID, r, testAdmissionPolicy, 5*time.Second, reservations, now); err != nil {
		t.Fatal("exact existing reservation replay refused", err)
	}
}
func TestAdmissionEvidenceRequiresExplicitPolicyBeforeAuthorityCalls(t *testing.T) {
	_, lookup, unit, _, _ := fixture(reviewlifecycle.Quiz)
	actor := Actor{ID: lookup.review.AuthorID, Role: "user"}
	calls := 0
	accounts := accountObservationFunc(func(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewAccountObservation, error) {
		calls++
		return outbound.ReviewAccountObservation{Request: r, Eligible: true, ObservedAt: unit.now}, nil
	})
	solves := solveObservationFunc(func(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewSolveObservation, error) {
		calls++
		return outbound.ReviewSolveObservation{Request: r, DistinctAccepted: 5, ObservedAt: unit.now}, nil
	})
	u := NewEligibilityAuthorities(lookup, accounts, solves, 5*time.Second, func() time.Time { return unit.now })
	for _, policy := range []string{"", "invalid policy", "secret\npolicy"} {
		got, err := u.ObserveAdmission(context.Background(), actor, uuid.NewString(), lookup.review.Binding.ReviewID, policy)
		if !errors.Is(err, reviewlifecycle.ErrUnavailable) || got != (AdmissionEvidence{}) || calls != 0 || lookup.calls != 0 {
			t.Fatal(got, err, calls, lookup.calls)
		}
	}
}

func TestPremiumAdmissionRechecksExpiryUnderLock(t *testing.T) {
	record, actor, current, now := admissionEvidenceFixture(t)
	actor.Role = rbac.RoleUser
	actor.PremiumUntil = now.Add(time.Second)
	current.Track = contenttrack.BeyondLeetcode
	record.Eligibility.Track = current.Track
	for _, at := range []time.Time{now, actor.PremiumUntil, actor.PremiumUntil.Add(time.Nanosecond)} {
		err := record.Recheck(actor, record.Request.RequestID, current, testAdmissionPolicy, 5*time.Second, nil, at)
		if at.Before(actor.PremiumUntil) && err != nil || !at.Before(actor.PremiumUntil) && !errors.Is(err, domain.ErrPermissionDenied) {
			t.Fatalf("expiry recheck: %v", err)
		}
	}
}
