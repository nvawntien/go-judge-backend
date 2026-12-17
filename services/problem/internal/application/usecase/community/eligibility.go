package community

import (
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// EligibilityEvidence is an internal policy input from the coordinated owner
// adapters, never a request DTO. Those adapters must enforce their accepted
// account/solve/freshness authority before constructing this complete binding.
// This policy does not implement or approve those external contracts.
type EligibilityEvidence struct {
	Track                  contenttrack.Track
	AuthorID               string
	Binding                reviewlifecycle.FrozenBinding
	AccountEligible        bool
	DistinctAccepted       int64
	ObservedAt, ValidUntil time.Time
}

// CheckSubmissionEligibility validates independent business policy without
// writing a reservation. Actual admission must recheck evidence expiry under
// the existing owning author lock and persist its evidence with the review.
func CheckSubmissionEligibility(actor Actor, track contenttrack.Track, binding reviewlifecycle.FrozenBinding, evidence *EligibilityEvidence, reservations []reviewlifecycle.Reservation, now time.Time) error {
	if err := actor.validate(); err != nil {
		return err
	}
	if binding.Validate() != nil {
		return reviewlifecycle.ErrInvalid
	}
	if evidence == nil || evidence.Track != track || evidence.AuthorID != actor.ID || evidence.Binding != binding || evidence.DistinctAccepted < 0 ||
		evidence.ObservedAt.IsZero() || evidence.ObservedAt.After(now) || evidence.ValidUntil.IsZero() || !now.Before(evidence.ValidUntil) || !evidence.ObservedAt.Before(evidence.ValidUntil) {
		return reviewlifecycle.ErrUnavailable
	}
	if !evidence.AccountEligible || evidence.DistinctAccepted < 5 {
		return domain.ErrPermissionDenied
	}
	if contenttrack.TrackAccess(track, actor.Role, actor.PremiumUntil, now) != contenttrack.Full {
		return domain.ErrPermissionDenied
	}
	_, err := reviewlifecycle.Reserve(actor.ID, binding, reservations)
	return err
}
