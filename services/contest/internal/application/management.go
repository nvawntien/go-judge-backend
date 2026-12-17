package application

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/contest/internal/domain"
)

type MetadataTx interface {
	Tx
	Metadata() (*domain.Metadata, error)
	SaveMetadata(domain.Metadata) error
}

// ProblemReservations is supplied only by the authenticated private Problem
// adapter. No public request can submit its own reservation evidence.
type ProblemReservations interface {
	Reserve(context.Context, string, domain.Intent, auth.Claims) (domain.ReservationEvidence, error)
}

type Management struct {
	release UnsupportedRelease
	store   Store
	core    *Core
	problem ProblemReservations
}

func NewManagement(store Store, core *Core, problem ProblemReservations) *Management {
	return &Management{store: store, core: core, problem: problem}
}

func (m *Management) WithRelease(r UnsupportedRelease) *Management {
	m.release = r
	return m
}

func (m *Management) Create(ctx context.Context, id, title string, draft domain.Schedule, actor auth.Claims) (domain.Metadata, error) {
	if actor.Role != rbac.RoleAdmin || !domain.IsCanonicalUUID(actor.UserID) {
		return domain.Metadata{}, ErrForbidden
	}
	title = strings.TrimSpace(title)
	if !domain.IsCanonicalUUID(id) || utf8.RuneCountInString(title) < 1 || utf8.RuneCountInString(title) > 200 || draft.Revision != 0 || !validSchedule(draft) {
		return domain.Metadata{}, ErrInvalid
	}
	var result domain.Metadata
	err := m.store.Transact(ctx, id, func(base Tx) error {
		tx, ok := base.(MetadataTx)
		if !ok {
			return ErrUnavailable
		}
		old, err := tx.Metadata()
		if err != nil {
			return err
		}
		if old != nil {
			if old.Title != title || !sameSchedule(old.Draft, draft) {
				return ErrConflict
			}
			result = *old
			return nil
		}
		now, err := tx.Now()
		if err != nil {
			return err
		}
		if !now.Before(draft.StartsAt) {
			return ErrConflict
		}
		contest, err := tx.Contest()
		if err != nil {
			return err
		}
		if contest != nil {
			return ErrConflict
		}
		if err = tx.SaveContest(domain.Contest{ID: id, SchedulerEvidenceComplete: true}); err != nil {
			return err
		}
		if m.release.TabSwitches && (m.release.Binding(now) == "" || !draft.EndsAt.Before(m.release.End)) {
			return ErrUnavailable
		}
		result = domain.Metadata{TabSwitchRule: m.release.TabSwitches, RatingReleaseID: m.release.Binding(now), Title: title, CreatorID: actor.UserID, Draft: draft, CreatedAt: now.UTC(), DisqualificationPolicy: &domain.DisqualificationDeclaration{Policy: domain.UnsupportedDisqualificationPolicy, RecordedAt: now.UTC()}}
		return tx.SaveMetadata(result)
	})
	if err != nil {
		return domain.Metadata{}, coreError(err)
	}
	return result, nil
}

func (m *Management) Rename(ctx context.Context, id, title string, revision int64, actor auth.Claims) error {
	return m.Edit(ctx, id, title, revision, nil, actor)
}

func (m *Management) Edit(ctx context.Context, id, title string, revision int64, proposedStart *time.Time, actor auth.Claims) error {
	if actor.Role != rbac.RoleAdmin || !domain.IsCanonicalUUID(actor.UserID) {
		return ErrForbidden
	}
	title = strings.TrimSpace(title)
	if !domain.IsCanonicalUUID(id) || utf8.RuneCountInString(title) < 1 || utf8.RuneCountInString(title) > 200 || revision < 0 {
		return ErrInvalid
	}
	err := m.store.Transact(ctx, id, func(base Tx) error {
		tx, ok := base.(MetadataTx)
		if !ok {
			return ErrUnavailable
		}
		metadata, err := tx.Metadata()
		if err != nil {
			return err
		}
		if metadata == nil {
			return ErrNotFound
		}
		contest, err := tx.Contest()
		if err != nil {
			return err
		}
		if contest == nil || contest.CurrentRevision != revision {
			return ErrConflict
		}
		start := metadata.Draft.StartsAt
		if revision > 0 {
			schedule, err := tx.Schedule(revision)
			if err != nil {
				return err
			}
			if schedule == nil {
				return ErrUnavailable
			}
			start = schedule.StartsAt
		}
		now, err := tx.Now()
		if err != nil {
			return err
		}
		if !now.Before(start) {
			return ErrConflict
		}
		if proposedStart != nil {
			if contest.Pending != nil || !now.Before(*proposedStart) {
				return ErrConflict
			}
			metadata.Draft.StartsAt = proposedStart.UTC()
			metadata.Draft.EndsAt = proposedStart.Add(domain.ContestDuration).UTC()
			if !validSchedule(metadata.Draft) || (metadata.TabSwitchRule && !metadata.Draft.EndsAt.Before(m.release.End)) {
				return ErrInvalid
			}
		}
		metadata.Title = title
		return tx.SaveMetadata(*metadata)
	})
	if err != nil {
		return publicError(err)
	}
	return nil
}

func (m *Management) Schedule(ctx context.Context, id string, revision int64, actor auth.Claims) (domain.Schedule, error) {
	if actor.Role != rbac.RoleAdmin || !domain.IsCanonicalUUID(actor.UserID) {
		return domain.Schedule{}, ErrForbidden
	}
	if !domain.IsCanonicalUUID(id) || revision < 0 {
		return domain.Schedule{}, ErrInvalid
	}
	if m.problem == nil {
		return domain.Schedule{}, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var draft domain.Schedule
	err := m.store.Transact(ctx, id, func(base Tx) error {
		tx, ok := base.(MetadataTx)
		if !ok {
			return ErrUnavailable
		}
		metadata, err := tx.Metadata()
		if err != nil {
			return err
		}
		if metadata == nil {
			return ErrNotFound
		}
		draft = metadata.Draft
		return nil
	})
	if err != nil {
		return domain.Schedule{}, publicError(err)
	}
	intent, err := m.core.BeginScheduleBy(ctx, id, revision, draft, actor.UserID)
	if err != nil {
		return domain.Schedule{}, err
	}
	evidence, err := m.problem.Reserve(ctx, id, intent, actor)
	if err != nil {
		return domain.Schedule{}, ErrUnavailable
	}
	return m.core.ConfirmSchedule(ctx, evidence)
}
