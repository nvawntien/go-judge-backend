// Package revocation adapts the existing Auth Redis session cutoff store.
package revocation

import (
	"context"
	"github.com/google/uuid"
	shared "go-judge-system/pkg/auth"
	"go-judge-system/services/notification/internal/domain"
)

type Redis struct{ Store shared.LogoutAllIATStore }

func (r Redis) Cutoff(ctx context.Context, owner uuid.UUID) (int64, error) {
	if r.Store == nil {
		return 0, domain.ErrUnavailable
	}
	cutoff, err := r.Store.GetLogoutAllIAT(ctx, owner.String())
	if err != nil || cutoff < 0 {
		return 0, domain.ErrUnavailable
	}
	return cutoff, nil
}
