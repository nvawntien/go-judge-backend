package user

import (
	"context"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain/accountstate"
	"time"
)

type ReviewAccountObservation struct {
	reader outbound.ReviewAccountStateReader
}

func NewReviewAccountObservation(reader outbound.ReviewAccountStateReader) *ReviewAccountObservation {
	return &ReviewAccountObservation{reader: reader}
}

// ObserveAccount returns only bound current eligibility. The private adapter
// must first authenticate/authorize Problem; it is not historical cutoff proof.
func (u *ReviewAccountObservation) ObserveAccount(ctx context.Context, request accountstate.ReviewRequest) (accountstate.ReviewObservation, error) {
	if err := ctx.Err(); err != nil {
		return accountstate.ReviewObservation{}, err
	}
	if err := request.Validate(); err != nil {
		return accountstate.ReviewObservation{}, err
	}
	if u == nil || u.reader == nil {
		return accountstate.ReviewObservation{}, accountstate.ErrUnavailable
	}
	id, _ := accountstate.CanonicalID(request.AuthorID) // validated above
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	state, observed, err := u.reader.ObserveCurrentAccountState(ctx, id)
	if ctx.Err() != nil {
		return accountstate.ReviewObservation{}, ctx.Err()
	}
	if err != nil || observed.IsZero() || observed.Year() < 1 || observed.Year() > 9999 {
		return accountstate.ReviewObservation{}, accountstate.ErrUnavailable
	}
	return accountstate.ReviewObservation{Request: request, Eligible: state.Visible(), ObservedAt: observed.UTC()}, nil
}
