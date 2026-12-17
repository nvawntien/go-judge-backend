// Package auth is the sole REST/SSE actor and row-visibility policy.
package auth

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"time"
)

type Role string

const (
	User      Role = "user"
	Moderator Role = "moderator"
	Admin     Role = "admin"
)

type Actor struct {
	UserID                 uuid.UUID
	Role                   Role
	SessionIAT, SessionEXP int64
	TrustedIngress         bool
}
type Revocations interface {
	Cutoff(context.Context, uuid.UUID) (int64, error)
}

func (a Actor) Check(ctx context.Context, now time.Time, r Revocations) error {
	if !a.TrustedIngress || a.UserID == uuid.Nil || a.SessionIAT < 0 || a.SessionIAT >= a.SessionEXP || a.SessionIAT > now.Unix() || now.Unix() >= a.SessionEXP {
		return domain.ErrUnauthenticated
	}
	if a.Role != User && a.Role != Moderator && a.Role != Admin {
		return domain.ErrForbidden
	}
	if r == nil {
		return domain.ErrUnavailable
	}
	cutoff, err := r.Cutoff(ctx, a.UserID)
	if err != nil {
		return domain.ErrUnavailable
	}
	if a.SessionIAT <= cutoff {
		return domain.ErrUnauthenticated
	}
	return nil
}

// Visible is the same predicate for list/count/read and SSE snapshots. Caller must also Check.
func (a Actor) Visible(owner uuid.UUID, kind string) bool {
	return owner == a.UserID && (kind != "moderator_digest" || a.Role == Moderator || a.Role == Admin)
}
