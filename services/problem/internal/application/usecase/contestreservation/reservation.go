package contestreservation

import (
	"context"
	"strings"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
)

type UseCase struct {
	repository outbound.ContestReservationRepository
}

func New(repository outbound.ContestReservationRepository) *UseCase {
	return &UseCase{repository: repository}
}

// Claims must originate from existing verified authentication/session middleware
// or an equivalent trusted application boundary, never a decoded command body.
// A future private adapter must additionally authenticate/authorize its workload.
func authorize(claims auth.Claims) error {
	if strings.TrimSpace(claims.UserID) == "" {
		return domain.ErrActorUnauthenticated
	}
	if claims.Role != rbac.RoleAdmin {
		return domain.ErrPermissionDenied
	}
	return nil
}

func (u *UseCase) Reserve(ctx context.Context, claims auth.Claims, c reservation.Command) (reservation.Evidence, error) {
	return u.apply(ctx, claims, c, reservation.Reserve)
}
func (u *UseCase) Reschedule(ctx context.Context, claims auth.Claims, c reservation.Command) (reservation.Evidence, error) {
	return u.apply(ctx, claims, c, reservation.Reschedule)
}
func (u *UseCase) apply(ctx context.Context, claims auth.Claims, c reservation.Command, kind reservation.Kind) (reservation.Evidence, error) {
	if err := authorize(claims); err != nil {
		return reservation.Evidence{}, err
	}
	if c.Kind != kind {
		return reservation.Evidence{}, domain.ErrInvalidInput
	}
	if err := c.Validate(); err != nil {
		return reservation.Evidence{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	result, err := u.repository.Apply(ctx, c.Canonical())
	if err != nil {
		return reservation.Evidence{}, err
	}
	if err := ctx.Err(); err != nil {
		return reservation.Evidence{}, err
	}
	return result, nil
}
func (u *UseCase) Resolve(ctx context.Context, claims auth.Claims, c reservation.Command) (*reservation.Evidence, error) {
	if err := authorize(claims); err != nil {
		return nil, err
	}
	if err := c.Validate(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	result, err := u.repository.Resolve(ctx, c.Canonical())
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
