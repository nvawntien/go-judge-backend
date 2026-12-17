package application

import (
	"context"
	"slices"
	"time"

	"go-judge-system/services/contest/internal/domain"
)

const ProblemVerificationCaller = "problem-verify-admission"
const SubmissionAdmissionCaller = "submission-contest-admission"

// AdmissionTx uses the existing Contest anchor and native owning transaction.
// Committed evidence is immutable; absence is not proof of Submission rollback.
type AdmissionTx interface {
	Tx
	Admission(operationID string) (*domain.Admission, error)
	InsertAdmission(domain.Admission) error
}

type Admissions struct{ store Store }

func NewAdmissions(store Store) *Admissions { return &Admissions{store: store} }

// Admit receives a caller already authenticated by the private transport adapter.
// The workload label is an additional method authorization check, not an identity
// credential. No public HTTP endpoint may accept this label from request input.
func (a *Admissions) Admit(ctx context.Context, caller string, binding domain.AdmissionBinding) (domain.Admission, error) {
	if caller != SubmissionAdmissionCaller || !validAdmissionBinding(binding) {
		return domain.Admission{}, ErrInvalid
	}
	if a == nil || a.store == nil {
		return domain.Admission{}, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var result domain.Admission
	err := a.store.Transact(ctx, binding.ContestID, func(base Tx) error {
		tx, ok := base.(AdmissionTx)
		if !ok {
			return ErrUnavailable
		}
		stored, err := tx.Admission(binding.OperationID)
		if err != nil {
			return err
		}
		if stored != nil {
			if !validAdmission(*stored, binding) {
				return ErrConflict
			}
			result = *stored
			return ctx.Err()
		}
		contest, err := tx.Contest()
		if err != nil {
			return err
		}
		if contest == nil || contest.CurrentRevision <= 0 || !contest.AdmissionClosedAt.IsZero() {
			return ErrConflict
		}
		schedule, err := tx.Schedule(contest.CurrentRevision)
		if err != nil {
			return err
		}
		if schedule == nil || schedule.Revision != contest.CurrentRevision || !validSchedule(*schedule) {
			return ErrUnavailable
		}
		if !slices.Contains(schedule.ProblemIDs, binding.ProblemID) {
			return ErrConflict
		}
		registration, err := tx.Registration(binding.UserID)
		if err != nil {
			return err
		}
		if registration == nil {
			return ErrConflict
		}
		if registration.UserID != binding.UserID || !domain.IsCanonicalUUID(registration.ID) {
			return ErrUnavailable
		}
		now, err := tx.Now()
		if err != nil {
			return err
		}
		if now.Before(schedule.StartsAt) || !now.Before(schedule.EndsAt) {
			return ErrConflict
		}
		result = domain.Admission{Binding: binding, RegistrationID: registration.ID,
			ScheduleRevision: schedule.Revision, AdmittedAt: now.UTC()}
		if err := ctx.Err(); err != nil {
			return err
		}
		return tx.InsertAdmission(result)
	})
	if err != nil {
		return domain.Admission{}, coreError(err)
	}
	if ctx.Err() != nil {
		return domain.Admission{}, ErrUnavailable
	}
	return result, nil
}

// Resolve recovers only the same complete binding, including after closure. A
// nil result means no committed Contest evidence was observed, not that a remote
// Submission transaction can no longer commit.
func (a *Admissions) Resolve(ctx context.Context, caller string, binding domain.AdmissionBinding) (*domain.Admission, error) {
	if (caller != SubmissionAdmissionCaller && caller != ProblemVerificationCaller) || !validAdmissionBinding(binding) {
		return nil, ErrInvalid
	}
	if a == nil || a.store == nil {
		return nil, ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var result *domain.Admission
	err := a.store.Transact(ctx, binding.ContestID, func(base Tx) error {
		tx, ok := base.(AdmissionTx)
		if !ok {
			return ErrUnavailable
		}
		stored, err := tx.Admission(binding.OperationID)
		if err != nil {
			return err
		}
		if stored != nil {
			if !validAdmission(*stored, binding) {
				return ErrConflict
			}
			copy := *stored
			result = &copy
		}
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

func validAdmissionBinding(binding domain.AdmissionBinding) bool {
	return domain.IsCanonicalUUID(binding.OperationID) && domain.IsCanonicalUUID(binding.ContestID) &&
		domain.IsCanonicalUUID(binding.UserID) && binding.ProblemID > 0 && binding.SubmissionID > 0
}

func validAdmission(admission domain.Admission, binding domain.AdmissionBinding) bool {
	return admission.Binding == binding && domain.IsCanonicalUUID(admission.RegistrationID) &&
		admission.ScheduleRevision > 0 && !admission.AdmittedAt.IsZero()
}
