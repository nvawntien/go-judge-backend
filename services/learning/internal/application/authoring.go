package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/domain"
)

// Actor is trusted gateway/authentication context, never a learner request body.
// Zero Actor is Guest. Malformed combinations (ID without role or vice versa)
// are rejected independently of the shared entitlement policy.
type Actor struct {
	UserID       string
	Role         rbac.Role
	PremiumUntil time.Time
}

func (a Actor) valid() bool {
	if a.UserID == "" {
		return a.Role == ""
	}
	_, ok := rbac.ParseRole(string(a.Role))
	return strings.TrimSpace(a.UserID) != "" && ok
}
func (a Actor) signedIn() bool { return a.valid() && a.UserID != "" }
func (a Actor) staff() bool {
	return a.signedIn() && (a.Role == rbac.RoleModerator || a.Role == rbac.RoleAdmin)
}

type Service struct{ store Store }

func New(store Store) *Service { return &Service{store: store} }

// Definition intentionally has no OwnerID; ownership comes from verified actor.
type Definition struct {
	ID, Title string
	Track     contenttrack.Track
	Published bool
	Nodes     []domain.Node
}

func (d Definition) roadmap(owner string) domain.Roadmap {
	return domain.Roadmap{ID: d.ID, Title: d.Title, OwnerID: owner, Track: d.Track, Published: d.Published, Nodes: d.Nodes}.Clone()
}
func (s *Service) Create(ctx context.Context, a Actor, d Definition) error {
	if !a.staff() {
		return ErrForbidden
	}
	candidate := d.roadmap(a.UserID)
	if err := candidate.Validate(); err != nil {
		return err
	}
	return s.store.Transact(ctx, func(tx Tx) error {
		_, err := tx.Roadmap(d.ID)
		if err == nil {
			return ErrConflict
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		return tx.PutRoadmap(candidate)
	})
}
func (s *Service) Update(ctx context.Context, a Actor, d Definition) error {
	if !a.staff() {
		return ErrForbidden
	}
	return s.store.Transact(ctx, func(tx Tx) error {
		current, err := tx.Roadmap(d.ID)
		if err != nil {
			return err
		}
		if a.Role != rbac.RoleAdmin && current.OwnerID != a.UserID {
			return ErrForbidden
		}
		candidate := d.roadmap(current.OwnerID)
		if err := candidate.Validate(); err != nil {
			return err
		}
		if candidate.Track != current.Track {
			return ErrConflict
		}
		return tx.PutRoadmap(candidate)
	})
}
