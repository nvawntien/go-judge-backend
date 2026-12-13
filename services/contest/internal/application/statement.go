package application

import (
	"context"
	"slices"
	"time"

	"go-judge-system/services/contest/internal/domain"
)

const ProblemStatementCaller = "problem-contest-statement"

type Statements struct{ store Store }

func NewStatements(store Store) *Statements { return &Statements{store: store} }

// AuthorizeStatement checks only Contest-owned selection, registration and time.
// The private adapter must authenticate Problem and the original verified actor;
// the workload label is NOT a credential or an HTTP header authorization path.
// Problem must separately check current Auth eligibility/content restrictions on
// every read. This observation never authorizes submissions, practice or testcases.
func (s *Statements) AuthorizeStatement(ctx context.Context, caller string, binding domain.StatementBinding) (domain.StatementAccess, error) {
	if caller != ProblemStatementCaller || !domain.IsCanonicalUUID(binding.ContestID) || !domain.IsCanonicalUUID(binding.UserID) || binding.ProblemID <= 0 {
		return domain.StatementAccess{}, ErrInvalid
	}
	if s == nil || s.store == nil {
		return domain.StatementAccess{}, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var result domain.StatementAccess
	err := s.store.Transact(ctx, binding.ContestID, func(tx Tx) error {
		contest, err := tx.Contest()
		if err != nil {
			return err
		}
		if contest == nil || contest.CurrentRevision <= 0 {
			return ErrNotFound
		}
		schedule, err := tx.Schedule(contest.CurrentRevision)
		if err != nil {
			return err
		}
		if schedule == nil || schedule.Revision != contest.CurrentRevision || !validSchedule(*schedule) {
			return ErrUnavailable
		}
		if !slices.Contains(schedule.ProblemIDs, binding.ProblemID) {
			return ErrForbidden
		}
		registration, err := tx.Registration(binding.UserID)
		if err != nil {
			return err
		}
		if registration == nil {
			return ErrForbidden
		}
		if registration.UserID != binding.UserID || !domain.IsCanonicalUUID(registration.ID) {
			return ErrUnavailable
		}
		now, err := tx.Now()
		if err != nil {
			return err
		}
		if now.Before(schedule.StartsAt) {
			return ErrForbidden
		}
		// Admission closure, standings and rating state intentionally do not participate
		// in read-only access; original registered participants retain access after end.
		result = domain.StatementAccess{Binding: binding, ScheduleRevision: schedule.Revision, RegistrationID: registration.ID, ObservedAt: now.UTC(), StartsAt: schedule.StartsAt.UTC(), ContestEndsAt: schedule.EndsAt.UTC(), Policy: domain.RegisteredStatementPolicy}
		return ctx.Err()
	})
	if err != nil {
		return domain.StatementAccess{}, publicError(err)
	}
	if ctx.Err() != nil {
		return domain.StatementAccess{}, ErrUnavailable
	}
	return result, nil
}
