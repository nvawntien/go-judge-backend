package application

import (
	"context"
	"time"

	"go-judge-system/services/contest/internal/domain"
)

const MaxReminderPage = 100

// SchedulingTx extends the owning transaction without changing the accepted
// authority port. All business records are written before publication locks.
type SchedulingTx interface {
	Tx
	Registrations(afterUserID string, limit int) ([]domain.Registration, error)
	ScheduledReminder(revision int64, userID string) (*domain.ReminderPublication, error)
	InsertScheduledReminder(domain.ReminderPublication) error
	PublishReminder(context.Context, domain.ReminderPublication) error
}

type ReminderPage struct {
	Reminders  []domain.ReminderPublication
	NextUserID string
	More       bool
}

// Scheduler is dormant: callers explicitly process one bounded Contest page or
// one late-registration/reschedule catch-up. It starts no worker or timer.
type Scheduler struct {
	store Store
	newID NewID
}

func NewScheduler(store Store, newID NewID) *Scheduler { return &Scheduler{store: store, newID: newID} }

// ProcessPage uses a stable UUID cursor. A fresh sweep starts with an empty
// cursor; late registrations before a previous cursor use CatchUp or that sweep.
func (s *Scheduler) ProcessPage(ctx context.Context, contestID string, revision int64, afterUserID string, limit int) (ReminderPage, error) {
	if s == nil || s.store == nil {
		return ReminderPage{}, ErrUnavailable
	}
	if !domain.IsCanonicalUUID(contestID) || revision <= 0 || limit < 1 || limit > MaxReminderPage ||
		(afterUserID != "" && !domain.IsCanonicalUUID(afterUserID)) {
		return ReminderPage{}, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var page ReminderPage
	err := s.store.Transact(ctx, contestID, func(base Tx) error {
		tx, ok := base.(SchedulingTx)
		if !ok {
			return ErrUnavailable
		}
		registrations, err := tx.Registrations(afterUserID, limit+1)
		if err != nil {
			return err
		}
		if len(registrations) > limit+1 {
			return ErrUnavailable
		}
		page.More = len(registrations) > limit
		if page.More {
			registrations = registrations[:limit]
		}
		pending := make([]domain.ReminderPublication, 0, len(registrations))
		for _, registration := range registrations {
			if err := ctx.Err(); err != nil {
				return err
			}
			if !domain.IsCanonicalUUID(registration.ID) || !domain.IsCanonicalUUID(registration.UserID) ||
				registration.UserID <= afterUserID {
				return ErrUnavailable
			}
			if page.NextUserID != "" && registration.UserID <= page.NextUserID {
				return ErrUnavailable
			}
			p, created, err := s.schedule(ctx, tx, contestID, revision, registration.UserID)
			if err != nil {
				return err
			}
			page.NextUserID = registration.UserID
			if p != nil {
				page.Reminders = append(page.Reminders, *p)
			}
			if created {
				pending = append(pending, *p)
			}
		}
		// Acquiring outbox stream locks is the final write phase for the page.
		for _, p := range pending {
			if err := publishBeforeStart(ctx, tx, p); err != nil {
				return err
			}
		}
		return ctx.Err()
	})
	if err != nil {
		return ReminderPage{}, coreError(err)
	}
	if ctx.Err() != nil {
		return ReminderPage{}, ErrUnavailable
	}
	return page, nil
}

func (s *Scheduler) CatchUp(ctx context.Context, contestID string, revision int64, userID string) (*domain.ReminderPublication, error) {
	if s == nil || s.store == nil {
		return nil, ErrUnavailable
	}
	if !domain.IsCanonicalUUID(contestID) || revision <= 0 || !domain.IsCanonicalUUID(userID) {
		return nil, ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var result *domain.ReminderPublication
	err := s.store.Transact(ctx, contestID, func(base Tx) error {
		tx, ok := base.(SchedulingTx)
		if !ok {
			return ErrUnavailable
		}
		p, created, err := s.schedule(ctx, tx, contestID, revision, userID)
		if err != nil {
			return err
		}
		if created {
			if err := publishBeforeStart(ctx, tx, *p); err != nil {
				return err
			}
		}
		result = p
		return ctx.Err()
	})
	if err != nil {
		return nil, coreError(err)
	}
	if ctx.Err() != nil {
		return nil, ErrUnavailable
	}
	return result, nil
}

func publishBeforeStart(ctx context.Context, tx SchedulingTx, p domain.ReminderPublication) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now, err := tx.Now()
	if err != nil {
		return err
	}
	if !validAuthorityTime(now) {
		return ErrUnavailable
	}
	if !now.Before(p.StartsAt) {
		return ErrConflict
	}
	publicationCtx, cancel := context.WithDeadline(ctx, p.StartsAt)
	err = tx.PublishReminder(publicationCtx, p)
	cancel()
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// A blocked enqueue cannot make later publications reuse its old clock.
	// Abort every staged business/publication row if cutoff is now observed.
	now, err = tx.Now()
	if err != nil {
		return err
	}
	if !validAuthorityTime(now) {
		return ErrUnavailable
	}
	if !now.Before(p.StartsAt) {
		return ErrConflict
	}
	return nil
}

func (s *Scheduler) schedule(ctx context.Context, tx SchedulingTx, contestID string, revision int64, userID string) (*domain.ReminderPublication, bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	// Recover a committed publication before reevaluation, including after start
	// or a reschedule. This is identity recovery, never another publication.
	existing, err := tx.ScheduledReminder(revision, userID)
	if err != nil {
		return nil, false, err
	}
	if existing != nil {
		if !validReminderPublication(*existing, contestID, revision, userID) {
			return nil, false, ErrConflict
		}
		schedule, err := tx.Schedule(revision)
		if err != nil {
			return nil, false, err
		}
		if schedule == nil || schedule.Revision != revision || !existing.StartsAt.Equal(schedule.StartsAt) {
			return nil, false, ErrConflict
		}
		return existing, false, nil
	}
	contest, err := tx.Contest()
	if err != nil {
		return nil, false, err
	}
	if contest == nil || contest.ID != contestID || contest.CurrentRevision != revision || contest.Pending != nil {
		return nil, false, nil
	}
	schedule, err := tx.Schedule(revision)
	if err != nil {
		return nil, false, err
	}
	if schedule == nil || schedule.Revision != revision || !validSchedule(*schedule) ||
		!validAuthorityTime(schedule.StartsAt) || !validAuthorityTime(schedule.EndsAt) ||
		!validAuthorityTime(schedule.StartsAt.Add(-30*time.Minute)) {
		return nil, false, ErrUnavailable
	}
	registration, err := tx.Registration(userID)
	if err != nil {
		return nil, false, err
	}
	if registration == nil {
		return nil, false, nil
	}
	if registration.UserID != userID || !domain.IsCanonicalUUID(registration.ID) {
		return nil, false, ErrConflict
	}
	// The adapter samples the primary clock only after the Contest anchor lock.
	now, err := tx.Now()
	if err != nil {
		return nil, false, err
	}
	if !validAuthorityTime(now) {
		return nil, false, ErrUnavailable
	}
	if now.Before(schedule.StartsAt.Add(-30*time.Minute)) || !now.Before(schedule.StartsAt) {
		return nil, false, nil
	}
	ids := make([]string, 3)
	if s.newID == nil {
		return nil, false, ErrUnavailable
	}
	for i := range ids {
		ids[i], err = s.newID()
		if err != nil || !domain.IsCanonicalUUID(ids[i]) {
			return nil, false, ErrUnavailable
		}
		for j := 0; j < i; j++ {
			if ids[i] == ids[j] {
				return nil, false, ErrUnavailable
			}
		}
	}
	// ID allocation and dependency work cannot retain an earlier eligibility
	// timestamp if the serialized operation has now crossed the cutoff.
	now, err = tx.Now()
	if err != nil {
		return nil, false, err
	}
	if !validAuthorityTime(now) {
		return nil, false, ErrUnavailable
	}
	if now.Before(schedule.StartsAt.Add(-30*time.Minute)) || !now.Before(schedule.StartsAt) {
		return nil, false, nil
	}
	p := domain.ReminderPublication{
		Reminder: domain.Reminder{ID: ids[0], FactID: ids[1], ContestID: contestID, Revision: revision, UserID: userID},
		StartsAt: schedule.StartsAt.UTC(), RemindAt: schedule.StartsAt.Add(-30 * time.Minute).UTC(),
		ExpiresAt: schedule.StartsAt.UTC(), OccurredAt: now.UTC(), PublicationID: ids[2],
	}
	if err := ctx.Err(); err != nil {
		return nil, false, err
	}
	if err := tx.InsertScheduledReminder(p); err != nil {
		return nil, false, err
	}
	return &p, true, nil
}

func validReminderPublication(p domain.ReminderPublication, contestID string, revision int64, userID string) bool {
	r := p.Reminder
	return r.ContestID == contestID && r.Revision == revision && r.UserID == userID &&
		domain.IsCanonicalUUID(r.ID) && domain.IsCanonicalUUID(r.FactID) && domain.IsCanonicalUUID(p.PublicationID) &&
		validAuthorityTime(p.StartsAt) && validAuthorityTime(p.ExpiresAt) && validAuthorityTime(p.RemindAt) && validAuthorityTime(p.OccurredAt) &&
		p.ExpiresAt.Equal(p.StartsAt) && p.RemindAt.Equal(p.StartsAt.Add(-30*time.Minute)) &&
		!p.OccurredAt.Before(p.RemindAt) && p.OccurredAt.Before(p.StartsAt)
}

// ReminderCandidate is a scan hint only. CatchUp checks eligibility again
// under the same contest lock used by registration and schedule changes.
type ReminderCandidate struct {
	ContestID, UserID string
	Revision          int64
}
type ReminderCandidates interface {
	DueReminders(context.Context, ReminderCandidate) ([]ReminderCandidate, error)
}

// Sweep advances past unavailable contests so a failing registration cannot
// permanently block others. Wrapping retries failures and late registrations.
func (s *Scheduler) Sweep(ctx context.Context, source ReminderCandidates, after ReminderCandidate) (ReminderCandidate, error) {
	batch, err := source.DueReminders(ctx, after)
	if err != nil {
		return after, err
	}
	var failure error
	for _, hint := range batch {
		if ctx.Err() != nil {
			return after, ctx.Err()
		}
		if _, err := s.CatchUp(ctx, hint.ContestID, hint.Revision, hint.UserID); err != nil {
			failure = err
		}
		after = hint
	}
	if len(batch) < MaxReminderPage {
		after = ReminderCandidate{}
	}
	return after, failure
}
