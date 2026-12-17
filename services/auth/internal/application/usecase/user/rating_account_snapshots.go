package user

import (
	"context"
	"errors"
	"time"

	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain/accountstate"
)

type RatingAccountSnapshots struct {
	store outbound.RatingAccountSnapshotStore
}

func NewRatingAccountSnapshots(store outbound.RatingAccountSnapshotStore) *RatingAccountSnapshots {
	return &RatingAccountSnapshots{store: store}
}

func (s *RatingAccountSnapshots) Snapshot(ctx context.Context, request accountstate.RatingAccountRequest) (accountstate.AccountEvidence, error) {
	if err := ctx.Err(); err != nil {
		return accountstate.AccountEvidence{}, err
	}
	r, err := request.Canonical()
	if err != nil {
		return accountstate.AccountEvidence{}, err
	}
	if s == nil || s.store == nil {
		return accountstate.AccountEvidence{}, accountstate.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	evidence, err := s.store.ResolveRatingAccountSnapshot(ctx, r)
	if ctx.Err() != nil {
		return accountstate.AccountEvidence{}, ctx.Err()
	}
	if errors.Is(err, accountstate.ErrBindingConflict) {
		return accountstate.AccountEvidence{}, accountstate.ErrBindingConflict
	}
	if errors.Is(err, accountstate.ErrInvalidBinding) {
		return accountstate.AccountEvidence{}, accountstate.ErrInvalidBinding
	}
	if err != nil || !evidence.ValidFor(r) {
		return accountstate.AccountEvidence{}, accountstate.ErrUnavailable
	}
	return evidence, nil
}
