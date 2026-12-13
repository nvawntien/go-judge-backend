package community

import (
	"context"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// EligibilityAuthorities joins owner observations, not their database rules.
// There is no production default lifetime: the integration owner must supply an
// accepted clock/freshness policy before wiring actual private owner adapters.
type EligibilityAuthorities struct {
	lookup   ReviewLookup
	accounts outbound.ReviewAccountAuthority
	solves   outbound.ReviewSolveAuthority
	lifetime time.Duration
	now      func() time.Time
}

func NewEligibilityAuthorities(lookup ReviewLookup, accounts outbound.ReviewAccountAuthority, solves outbound.ReviewSolveAuthority, lifetime time.Duration, now func() time.Time) *EligibilityAuthorities {
	if now == nil {
		now = time.Now
	}
	return &EligibilityAuthorities{lookup: lookup, accounts: accounts, solves: solves, lifetime: lifetime, now: now}
}

// Observe resolves canonical ownership and exact frozen identity before any
// authority call. The returned evidence is not an admission or reservation.
// The admission transaction must recheck it with real locked reservations.
func (u *EligibilityAuthorities) observe(ctx context.Context, actor Actor, requestID, reviewID string) (authorityObservations, error) {
	fail := func(err error) (authorityObservations, error) {
		return authorityObservations{}, operationError(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if err := actor.validate(); err != nil {
		return authorityObservations{}, err
	}
	if !validID(requestID) || !validID(reviewID) {
		return authorityObservations{}, reviewlifecycle.ErrInvalid
	}
	if u == nil || u.lookup == nil || u.accounts == nil || u.solves == nil || u.lifetime <= 0 || u.now == nil {
		return fail(reviewlifecycle.ErrUnavailable)
	}
	r, err := u.lookup.Get(ctx, reviewID)
	if err != nil {
		return fail(err)
	}
	if ctx.Err() != nil {
		return fail(ctx.Err())
	}
	if r.Binding.Validate() != nil || r.Binding.ReviewID != reviewID || !validID(r.AuthorID) || !r.Track.Valid() {
		return fail(reviewlifecycle.ErrUnavailable)
	}
	if r.Deleted {
		return authorityObservations{}, domain.ErrProblemNotFound
	}
	if r.AuthorID != actor.ID {
		return authorityObservations{}, domain.ErrPermissionDenied
	}
	if contenttrack.TrackAccess(r.Track, actor.Role, actor.PremiumUntil, u.now()) != contenttrack.Full || r.Track != contenttrack.DSA {
		return authorityObservations{}, domain.ErrPermissionDenied
	}
	req := outbound.ReviewAuthorityRequest{RequestID: requestID, AuthorID: r.AuthorID, ReviewID: r.Binding.ReviewID, RevisionID: r.Binding.RevisionID, Purpose: outbound.ReviewAdmissionPurpose}
	// Fixed call budgets bound work, not freshness or authority. A shorter caller
	// deadline always wins; cancellation is checked even if an adapter ignores it.
	accountCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	account, err := u.accounts.ObserveAccount(accountCtx, req)
	callErr := accountCtx.Err()
	cancel()
	if callErr != nil {
		return fail(callErr)
	}
	if err != nil {
		return fail(reviewlifecycle.ErrUnavailable)
	}
	if account.Request != req || !u.fresh(account.ObservedAt, u.now()) {
		return fail(reviewlifecycle.ErrUnavailable)
	}
	if !account.Eligible {
		return authorityObservations{}, domain.ErrPermissionDenied
	}
	solveCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	solves, err := u.solves.ObserveSolves(solveCtx, req)
	callErr = solveCtx.Err()
	cancel()
	if callErr != nil {
		return fail(callErr)
	}
	if err != nil {
		return fail(reviewlifecycle.ErrUnavailable)
	}
	now := u.now()
	if solves.Request != req || solves.DistinctAccepted < 0 || !u.fresh(solves.ObservedAt, now) || !u.fresh(account.ObservedAt, now) {
		return fail(reviewlifecycle.ErrUnavailable)
	}
	expiry := account.ObservedAt.Add(u.lifetime)
	if other := solves.ObservedAt.Add(u.lifetime); other.Before(expiry) {
		expiry = other
	}
	observed := account.ObservedAt
	if solves.ObservedAt.After(observed) {
		observed = solves.ObservedAt
	}
	evidence := EligibilityEvidence{AuthorID: r.AuthorID, Binding: r.Binding, AccountEligible: account.Eligible, DistinctAccepted: solves.DistinctAccepted, ObservedAt: observed, ValidUntil: expiry}
	if err := CheckSubmissionEligibility(actor, r.Track, r.Binding, &evidence, nil, now); err != nil {
		return fail(err)
	}
	if ctx.Err() != nil {
		return fail(ctx.Err())
	}
	return authorityObservations{eligibility: evidence, request: req, account: account, solves: solves}, nil
}
func (u *EligibilityAuthorities) fresh(observed, now time.Time) bool {
	return !observed.IsZero() && observed.Year() >= 1 && observed.Year() <= 9999 && !observed.After(now) && now.Before(observed.Add(u.lifetime))
}

// Observe retains the accepted eligibility-only contract for existing callers.
func (u *EligibilityAuthorities) Observe(ctx context.Context, actor Actor, requestID, reviewID string) (EligibilityEvidence, error) {
	result, err := u.observe(ctx, actor, requestID, reviewID)
	return result.eligibility, err
}
