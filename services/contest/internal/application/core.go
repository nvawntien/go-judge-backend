package application

import (
	"context"
	"errors"
	"go-judge-system/pkg/contestwindow"
	"math"
	"slices"
	"time"

	"go-judge-system/services/contest/internal/domain"
)

// Core manages Contest's schedule and registration through an owning transaction.
type Core struct {
	store Store
	newID NewID
}

func NewCore(store Store, newID NewID) *Core {
	return &Core{store: store, newID: newID}
}

// BeginSchedule records a recoverable operation before Problem is contacted.
// The proposed revision is assigned here from the caller's expected current revision.
func (c *Core) BeginSchedule(ctx context.Context, contestID string, expectedRevision int64, proposed domain.Schedule) (domain.Intent, error) {
	return c.beginSchedule(ctx, contestID, expectedRevision, proposed, "")
}

func (c *Core) BeginScheduleBy(ctx context.Context, contestID string, expectedRevision int64, proposed domain.Schedule, scheduler string) (domain.Intent, error) {
	if !domain.IsCanonicalUUID(scheduler) {
		return domain.Intent{}, ErrInvalid
	}
	return c.beginSchedule(ctx, contestID, expectedRevision, proposed, scheduler)
}

func (c *Core) beginSchedule(ctx context.Context, contestID string, expectedRevision int64, proposed domain.Schedule, scheduler string) (domain.Intent, error) {
	if !domain.IsCanonicalUUID(contestID) || expectedRevision < 0 || expectedRevision == math.MaxInt64 ||
		proposed.Revision != 0 || !validSchedule(proposed) {
		return domain.Intent{}, ErrInvalid
	}
	proposed.Revision = expectedRevision + 1
	proposed.StartsAt = proposed.StartsAt.UTC()
	proposed.EndsAt = proposed.EndsAt.UTC()
	proposed.ProblemIDs = slices.Clone(proposed.ProblemIDs)

	var result domain.Intent
	err := c.store.Transact(ctx, contestID, func(tx Tx) error {
		contest, err := tx.Contest()
		if err != nil {
			return err
		}
		if contest == nil {
			contest = &domain.Contest{ID: contestID}
		}
		if contest.CurrentRevision == proposed.Revision && contest.LastConfirmedOperationID != "" {
			current, err := tx.Schedule(proposed.Revision)
			if err != nil {
				return err
			}
			if current != nil && sameSchedule(*current, proposed) {
				result = domain.Intent{OperationID: contest.LastConfirmedOperationID, Schedule: *current}
				return recordScheduler(tx, contest, scheduler, proposed.StartsAt)
			}
		}
		if contest.CurrentRevision != expectedRevision {
			return ErrConflict
		}
		if contest.Pending != nil {
			if !sameSchedule(contest.Pending.Schedule, proposed) {
				return ErrConflict
			}
			result = *contest.Pending
			return recordScheduler(tx, contest, scheduler, proposed.StartsAt)
		}
		if !contest.AdmissionClosedAt.IsZero() {
			return ErrConflict
		}
		if err := checkScheduleTransition(tx, expectedRevision, proposed); err != nil {
			return err
		}
		operationID, err := c.newID()
		if err != nil || !domain.IsCanonicalUUID(operationID) {
			return ErrUnavailable
		}
		result = domain.Intent{OperationID: operationID, SchedulerID: scheduler, Schedule: proposed}
		contest.Pending = &result
		if domain.IsCanonicalUUID(scheduler) && !slices.Contains(contest.SchedulerIDs, scheduler) {
			contest.SchedulerIDs = append(contest.SchedulerIDs, scheduler)
		}
		return tx.SaveContest(*contest)
	})
	if err != nil {
		return domain.Intent{}, coreError(err)
	}
	result.Schedule.ProblemIDs = slices.Clone(result.Schedule.ProblemIDs)
	return result, nil
}

// ConfirmSchedule accepts evidence only from the internal Problem reservation
// boundary. That boundary must authenticate Problem and reconcile each reservation
// for this operation and revision before passing a complete evidence set here.
func (c *Core) ConfirmSchedule(ctx context.Context, evidence domain.ReservationEvidence) (domain.Schedule, error) {
	if !domain.IsCanonicalUUID(evidence.ContestID) || !domain.IsCanonicalUUID(evidence.OperationID) || evidence.Revision <= 0 {
		return domain.Schedule{}, ErrInvalid
	}

	var result domain.Schedule
	err := c.store.Transact(ctx, evidence.ContestID, func(tx Tx) error {
		contest, err := tx.Contest()
		if err != nil {
			return err
		}
		if contest == nil {
			return ErrConflict
		}
		if contest.CurrentRevision == evidence.Revision && contest.LastConfirmedOperationID == evidence.OperationID {
			schedule, err := tx.Schedule(evidence.Revision)
			if err != nil {
				return err
			}
			if schedule == nil {
				return ErrUnavailable
			}
			if !matchesReservations(*schedule, evidence) {
				return ErrConflict
			}
			result = *schedule
			return nil
		}
		pending := contest.Pending
		if pending == nil || pending.OperationID != evidence.OperationID || !matchesReservations(pending.Schedule, evidence) {
			return ErrConflict
		}
		if err := checkScheduleTransition(tx, contest.CurrentRevision, pending.Schedule); err != nil {
			return err
		}
		if err := tx.InsertSchedule(pending.Schedule); err != nil {
			return err
		}
		contest.CurrentRevision = pending.Schedule.Revision
		contest.LastConfirmedOperationID = pending.OperationID
		if domain.IsCanonicalUUID(contest.Pending.SchedulerID) {
			if !slices.Contains(contest.SchedulerIDs, contest.Pending.SchedulerID) {
				contest.SchedulerIDs = append(contest.SchedulerIDs, contest.Pending.SchedulerID)
			}
		} else {
			contest.SchedulerEvidenceComplete = false
		}
		contest.Pending = nil
		result = pending.Schedule
		return tx.SaveContest(*contest)
	})
	if err != nil {
		return domain.Schedule{}, coreError(err)
	}
	result.ProblemIDs = slices.Clone(result.ProblemIDs)
	return result, nil
}

// Register stores one committed registration and its required publication.
// Its participant identity must come from the trusted caller boundary.
func (c *Core) Register(ctx context.Context, contestID, userID string) (domain.Registration, error) {
	if !domain.IsCanonicalUUID(contestID) || !domain.IsCanonicalUUID(userID) {
		return domain.Registration{}, ErrInvalid
	}

	var result domain.Registration
	err := c.store.Transact(ctx, contestID, func(tx Tx) error {
		contest, err := tx.Contest()
		if err != nil {
			return err
		}
		if contest == nil || contest.CurrentRevision == 0 {
			return ErrConflict
		}
		registration, err := tx.Registration(userID)
		if err != nil {
			return err
		}
		if registration != nil {
			result = *registration
			return nil
		}
		schedule, err := tx.Schedule(contest.CurrentRevision)
		if err != nil {
			return err
		}
		if schedule == nil {
			return ErrUnavailable
		}
		now, err := tx.Now()
		if err != nil {
			return err
		}
		if !contest.AdmissionClosedAt.IsZero() || !now.Before(schedule.EndsAt) {
			return ErrConflict
		}
		registrationID, err := c.newID()
		if err != nil || !domain.IsCanonicalUUID(registrationID) {
			return ErrUnavailable
		}
		result = domain.Registration{ID: registrationID, UserID: userID}
		if err := tx.InsertRegistration(result); err != nil {
			return err
		}
		return tx.PublishRegistration(domain.RegistrationPublication{
			ContestID: contestID, Registration: result, OccurredAt: now.UTC(),
		})
	})
	if err != nil {
		return domain.Registration{}, coreError(err)
	}
	return result, nil
}

func checkScheduleTransition(tx Tx, currentRevision int64, proposed domain.Schedule) error {
	if currentRevision == math.MaxInt64 || proposed.Revision != currentRevision+1 {
		return ErrConflict
	}
	now, err := tx.Now()
	if err != nil {
		return err
	}
	if !now.Before(proposed.StartsAt) {
		return ErrConflict
	}
	if currentRevision == 0 {
		return nil
	}
	current, err := tx.Schedule(currentRevision)
	if err != nil {
		return err
	}
	if current == nil {
		return ErrUnavailable
	}
	// The approved slice only reschedules the existing Problem reservations.
	// Changing the selection also requires evidence covering superseded reservations.
	if !now.Before(current.StartsAt) || current.StartsAt.Equal(proposed.StartsAt) ||
		!slices.Equal(current.ProblemIDs, proposed.ProblemIDs) {
		return ErrConflict
	}
	return nil
}

func validSchedule(schedule domain.Schedule) bool {
	if schedule.StartsAt.IsZero() || schedule.StartsAt.UTC().Year() < 1 || schedule.EndsAt.UTC().Year() > 9999 || !contestwindow.Valid(schedule.EndsAt.Sub(schedule.StartsAt)) ||
		len(schedule.ProblemIDs) != 4 {
		return false
	}
	seen := make(map[int64]struct{}, len(schedule.ProblemIDs))
	for _, id := range schedule.ProblemIDs {
		if id <= 0 {
			return false
		}
		seen[id] = struct{}{}
	}
	return len(seen) == len(schedule.ProblemIDs)
}

func sameSchedule(left, right domain.Schedule) bool {
	return left.Revision == right.Revision && left.StartsAt.Equal(right.StartsAt) &&
		left.EndsAt.Equal(right.EndsAt) && slices.Equal(left.ProblemIDs, right.ProblemIDs)
}

func matchesReservations(schedule domain.Schedule, evidence domain.ReservationEvidence) bool {
	if schedule.Revision != evidence.Revision || !schedule.StartsAt.Equal(evidence.StartsAt) ||
		!schedule.EndsAt.Equal(evidence.EndsAt) || len(schedule.ProblemIDs) != len(evidence.ConfirmedProblemIDs) {
		return false
	}
	expected := make(map[int64]struct{}, len(schedule.ProblemIDs))
	for _, id := range schedule.ProblemIDs {
		expected[id] = struct{}{}
	}
	for _, id := range evidence.ConfirmedProblemIDs {
		if _, found := expected[id]; !found {
			return false
		}
		delete(expected, id)
	}
	return len(expected) == 0
}

func coreError(err error) error {
	for _, category := range []error{ErrInvalid, ErrConflict} {
		if errors.Is(err, category) {
			return category
		}
	}
	return ErrUnavailable
}

// Record every verified scheduling actor before an outbound reservation call.
// A new actor cannot acquire historical scheduling provenance after start.
func recordScheduler(tx Tx, contest *domain.Contest, scheduler string, start time.Time) error {
	if scheduler == "" || slices.Contains(contest.SchedulerIDs, scheduler) {
		return nil
	}
	now, err := tx.Now()
	if err != nil {
		return err
	}
	if !now.Before(start) {
		return ErrConflict
	}
	contest.SchedulerIDs = append(contest.SchedulerIDs, scheduler)
	return tx.SaveContest(*contest)
}
