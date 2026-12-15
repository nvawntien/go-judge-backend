package community

import (
	"context"
	"time"

	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type authorityObservations struct {
	eligibility EligibilityEvidence
	request     outbound.ReviewAuthorityRequest
	account     outbound.ReviewAccountObservation
	solves      outbound.ReviewSolveObservation
}

// AdmissionEvidence preserves original owner facts; it is not a public DTO or a
// substitute admission receipt. Only the owning transaction may persist it.
type AdmissionEvidence struct {
	Eligibility    EligibilityEvidence
	Request        outbound.ReviewAuthorityRequest
	Account        outbound.ReviewAccountObservation
	Solves         outbound.ReviewSolveObservation
	PolicyRevision string
	Lifetime       time.Duration
}

// ObserveAdmission is additive over the accepted authority orchestration. An
// explicit accepted policy is supplied by trusted composition, never HTTP input.
func (u *EligibilityAuthorities) ObserveAdmission(ctx context.Context, actor Actor, requestID, reviewID, policyRevision string) (AdmissionEvidence, error) {
	if err := ctx.Err(); err != nil {
		return AdmissionEvidence{}, err
	}
	if !validPolicyRevision(policyRevision) {
		return AdmissionEvidence{}, reviewlifecycle.ErrUnavailable
	}
	result, err := u.observe(ctx, actor, requestID, reviewID)
	if err != nil {
		return AdmissionEvidence{}, err
	}
	return AdmissionEvidence{Eligibility: result.eligibility, Request: result.request, Account: result.account, Solves: result.solves, PolicyRevision: policyRevision, Lifetime: u.lifetime}, nil
}

func validPolicyRevision(value string) bool {
	if len(value) == 0 || len(value) > 64 {
		return false
	}
	for _, c := range value {
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '.' || c == '_') {
			return false
		}
	}
	return true
}

// Recheck must run after the owning admission locks and canonical identity
// reload. It performs no external calls and never replaces original evidence.
func (e AdmissionEvidence) Recheck(actor Actor, requestID string, current Review, policyRevision string, lifetime time.Duration, reservations []reviewlifecycle.Reservation, now time.Time) error {
	if err := actor.validate(); err != nil {
		return err
	}
	if current.Binding.Validate() != nil || !validID(current.AuthorID) || !current.Track.Valid() {
		return reviewlifecycle.ErrUnavailable
	}
	if current.Deleted {
		return domain.ErrProblemNotFound
	}
	if current.AuthorID != actor.ID {
		return domain.ErrPermissionDenied
	}
	if current.Track != e.Eligibility.Track || current.Binding != e.Eligibility.Binding {
		return reviewlifecycle.ErrConflict
	}
	if !validPolicyRevision(policyRevision) || e.PolicyRevision != policyRevision || lifetime <= 0 || e.Lifetime != lifetime {
		return reviewlifecycle.ErrUnavailable
	}
	req := e.Request
	if !validID(requestID) || req.RequestID != requestID || req.AuthorID != actor.ID || req.ReviewID != current.Binding.ReviewID || req.RevisionID != current.Binding.RevisionID || req.Purpose != outbound.ReviewAdmissionPurpose || e.Account.Request != req || e.Solves.Request != req {
		return reviewlifecycle.ErrUnavailable
	}
	guard := EligibilityAuthorities{lifetime: lifetime}
	if !guard.fresh(e.Account.ObservedAt, now) || !guard.fresh(e.Solves.ObservedAt, now) || e.Solves.DistinctAccepted < 0 {
		return reviewlifecycle.ErrUnavailable
	}
	expiry := e.Account.ObservedAt.Add(lifetime)
	if other := e.Solves.ObservedAt.Add(lifetime); other.Before(expiry) {
		expiry = other
	}
	observed := e.Account.ObservedAt
	if e.Solves.ObservedAt.After(observed) {
		observed = e.Solves.ObservedAt
	}
	want := EligibilityEvidence{Track: current.Track, AuthorID: req.AuthorID, Binding: current.Binding, AccountEligible: e.Account.Eligible, DistinctAccepted: e.Solves.DistinctAccepted, ObservedAt: observed, ValidUntil: expiry}
	if e.Eligibility != want {
		return reviewlifecycle.ErrUnavailable
	}
	return CheckSubmissionEligibility(actor, current.Track, current.Binding, &e.Eligibility, reservations, now)
}
