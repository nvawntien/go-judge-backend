package application

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/contest/internal/domain"
)

const TabSwitchPolicy = "contest-tab-switch-v1"
const SwitchThreshold = 3

type FocusTx interface {
	RatingTx
	SwitchCount(user, event string) (int, bool, error)
	InsertSwitch(user, event string, ordinal int, at time.Time) error
	Flagged(start, end time.Time) ([]string, error)
}

type Focus struct {
	store   Store
	release UnsupportedRelease
}

func NewFocus(store Store, release UnsupportedRelease) *Focus { return &Focus{store, release} }

func (f *Focus) within(ctx context.Context, id string, fn func(FocusTx, domain.Metadata) error) error {
	if !domain.IsCanonicalUUID(id) {
		return ErrInvalid
	}
	if f == nil || f.store == nil || !f.release.TabSwitches || !f.release.Standard {
		return ErrUnavailable
	}
	err := f.store.Transact(ctx, id, func(base Tx) error {
		tx, ok := base.(FocusTx)
		if !ok {
			return ErrUnavailable
		}
		m, err := tx.Metadata()
		if err != nil || m == nil || !f.release.CoversCreation(*m) {
			return ErrUnavailable
		}
		return fn(tx, *m)
	})
	if err != nil {
		return publicError(err)
	}
	return nil
}

func focusWindow(tx FocusTx) (domain.Schedule, error) {
	c, err := tx.Contest()
	if err != nil || c == nil {
		return domain.Schedule{}, ErrUnavailable
	}
	if c.CurrentRevision <= 0 {
		return domain.Schedule{}, ErrConflict
	}
	s, err := tx.Schedule(c.CurrentRevision)
	if err != nil || s == nil || s.Revision != c.CurrentRevision || !validSchedule(*s) {
		return domain.Schedule{}, ErrUnavailable
	}
	return *s, nil
}

func (f *Focus) Report(ctx context.Context, id, event string, a auth.Claims) (int, error) {
	if !a.Role.AtLeast(rbac.RoleUser) || !domain.IsCanonicalUUID(a.UserID) {
		return 0, ErrForbidden
	}
	if !domain.IsCanonicalUUID(event) {
		return 0, ErrInvalid
	}
	var count int
	err := f.within(ctx, id, func(tx FocusTx, m domain.Metadata) error {
		if !m.TabSwitchRule {
			return ErrNotFound
		}
		r, err := tx.Registration(a.UserID)
		if err != nil {
			return err
		}
		if r == nil || r.UserID != a.UserID {
			return ErrForbidden
		}
		s, err := focusWindow(tx)
		if err != nil {
			return err
		}
		state, err := tx.ResultState()
		if err != nil {
			return err
		}
		now, err := tx.Now()
		if err != nil {
			return err
		}
		if state.Finalized || now.Before(s.StartsAt) || !now.Before(s.EndsAt) {
			return ErrConflict
		}
		n, seen, err := tx.SwitchCount(a.UserID, event)
		if err != nil || n < 0 || n > SwitchThreshold {
			return ErrUnavailable
		}
		count = n
		if seen || n == SwitchThreshold {
			return nil
		}
		count++
		return tx.InsertSwitch(a.UserID, event, count, now.UTC())
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}

func (f *Focus) Review(ctx context.Context, id string, a auth.Claims) ([]string, error) {
	if !a.Role.AtLeast(rbac.RoleModerator) || !domain.IsCanonicalUUID(a.UserID) {
		return nil, ErrForbidden
	}
	var ids []string
	err := f.within(ctx, id, func(tx FocusTx, m domain.Metadata) error {
		if !m.TabSwitchRule {
			return ErrNotFound
		}
		state, err := tx.ResultState()
		if err != nil {
			return err
		}
		if !state.Finalized {
			return ErrConflict
		}
		s, err := focusWindow(tx)
		if err != nil {
			return err
		}
		ids, err = tx.Flagged(s.StartsAt, s.EndsAt)
		return err
	})
	if err != nil {
		return nil, err
	}
	return ids, nil
}

// Snapshot binds the flag decision to the same frozen participant set used by Rating.
func (f *Focus) Snapshot(ctx context.Context, request domain.RatingEligibilityRequest) (domain.RatingFlagEvidence, error) {
	var result domain.RatingFlagEvidence
	q, err := canonicalRatingRequest(request)
	if err != nil {
		return result, err
	}
	err = f.within(ctx, q.ContestID, func(tx FocusTx, m domain.Metadata) error {
		if !m.TabSwitchRule {
			var err error
			result, err = (UnsupportedFlags{Release: f.release}).Snapshot(ctx, q)
			return err
		}
		state, err := tx.ResultState()
		if err != nil || !state.Finalized || state.RatingInputID != q.RatingInputID || state.SnapshotID != q.SnapshotID || !state.SnapshotCutoff.Equal(q.Cutoff) {
			return ErrUnavailable
		}
		ids, err := frozenRatingParticipants(tx, state)
		if err != nil || !slices.Equal(ids, q.Participants) {
			return ErrUnavailable
		}
		s, err := focusWindow(tx)
		if err != nil || q.Cutoff.Before(s.EndsAt) || !q.Cutoff.Before(f.release.End) {
			return ErrUnavailable
		}
		flags, err := tx.Flagged(s.StartsAt, s.EndsAt)
		if err != nil || flags == nil {
			return ErrUnavailable
		}
		result = domain.RatingFlagEvidence{Capability: domain.RatingCapabilityEvidence{Scope: q, Complete: true, Capability: domain.DisqualificationAvailable, Policy: TabSwitchPolicy, CoverageStartedAt: m.CreatedAt, CoverageEndedAt: &f.release.End}, FlaggedUserIDs: []string{}}
		for _, user := range flags {
			if _, ok := slices.BinarySearch(ids, user); ok {
				result.FlaggedUserIDs = append(result.FlaggedUserIDs, user)
			}
		}
		body, err := json.Marshal(result)
		if err != nil {
			return err
		}
		result.Capability.ID = uuid.NewSHA1(uuid.NameSpaceOID, body).String()
		return nil
	})
	if err != nil {
		return domain.RatingFlagEvidence{}, err
	}
	return result, nil
}
