package reminder

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// SerializedWriter admits the effect at the last locked decision in the
// owning database. It cannot be replaced by a preflight deadline estimate.
type SerializedWriter interface {
	AdmitDecision(context.Context, LogicalReminder, entity.ReminderDecision, uuid.UUID, time.Time) (entity.OutcomeEvidence, error)
}

type InAppDeliveries interface {
	FirstInAppAttempt
	InAppReportStore
}

// DeliverInApp runs only for the original fence owner. After an uncertain
// commit, recovery reads the winning evidence and never replays admission.
func (r *AttemptRecovery) DeliverInApp(ctx context.Context, store InAppDeliveries, writer SerializedWriter, fact LogicalReminder, owner uuid.UUID) error {
	if writer == nil || store == nil || owner == uuid.Nil {
		return domain.ErrUnapproved
	}
	state, err := r.beginInApp(ctx, store, fact, owner, true)
	if err != nil {
		return err
	}
	return r.completeInApp(ctx, store, writer, fact, owner, state)
}

func (r *AttemptRecovery) completeInApp(ctx context.Context, store InAppReportStore, writer SerializedWriter, fact LogicalReminder, owner uuid.UUID, state entity.AttemptState) error {
	d := state.Decision
	if d.Binding.Fence.OwnerID != owner {
		return domain.ErrStaleFence
	}
	if d.Decision != entity.DecisionGranted || d.Grant == nil {
		return domain.ErrUnapproved
	}
	if err := validateInApp(d.Binding, state); err != nil {
		return err
	}
	cutoff := d.Grant.NotAfter
	if deadline, ok := ctx.Deadline(); ok && deadline.Before(cutoff) {
		cutoff = deadline
	}
	if d.Binding.StartsAt.Before(cutoff) {
		cutoff = d.Binding.StartsAt
	}
	call, cancel := context.WithDeadline(ctx, cutoff)
	defer cancel()
	if call.Err() != nil {
		return call.Err()
	}
	outcome, err := writer.AdmitDecision(call, fact, d, owner, cutoff)
	if err != nil {
		return safeError(err)
	}
	if outcome.Binding != d.Binding || outcome.GrantID != d.Grant.ID || outcome.Outcome != entity.EffectCommitted {
		return domain.ErrConflict
	}
	return r.ResumeInAppReport(ctx, store, fact)
}

// InAppPending identifies the original attempt. OwnerID is evidence, never
// an instruction for the current worker to assume that identity.
type InAppPending struct {
	Fact             LogicalReminder
	Fence            entity.Fence
	LeaseUntil       time.Time
	MayAdvance, Seal bool
}

type InAppRecoveryStore interface {
	InAppReevaluation
	InAppReportStore
	AdvanceDecision(context.Context, entity.Fence, entity.ReminderDecision) (bool, error)
}

// Track only the first grant CAS committed during this operation. Re-reading
// an existing grant after a crash cannot reopen the execution path.
type grantTransition struct {
	InAppRecoveryStore
	won, observer bool
}

func (s *grantTransition) StoreDecisionCAS(ctx context.Context, f entity.Fence, d entity.ReminderDecision) error {
	// A concurrent observer must not consume the live owner's first grant CAS.
	if s.observer && d.Decision == entity.DecisionGranted {
		return domain.ErrStaleFence
	}
	changed, err := s.AdvanceDecision(ctx, f, d)
	s.won = err == nil && changed && d.Decision == entity.DecisionGranted
	return err
}

func (r *AttemptRecovery) ResumeInApp(ctx context.Context, store InAppRecoveryStore, writer SerializedWriter, item InAppPending, worker uuid.UUID) error {
	if store == nil || worker == uuid.Nil {
		return domain.ErrUnapproved
	}
	op, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	live := item.MayAdvance && !item.Seal && worker == item.Fence.OwnerID && time.Now().Before(item.LeaseUntil)
	transition := &grantTransition{InAppRecoveryStore: store, observer: item.MayAdvance && !live}
	var state entity.AttemptState
	var err error
	if live {
		call, stop := context.WithDeadline(op, item.LeaseUntil)
		defer stop()
		state, err = r.ReevaluateInApp(call, transition, item.Fact, item.Fence, worker)
	} else {
		// The previous reservation may have stopped before or after sending
		// the seal. Observe first. Resolve can spend the last two calls on
		// a serialized seal and, only if its reply is uncertain, an observe.
		state, err = r.RecoverInApp(op, transition, item.Fact, item.Fence, false)
		if err == nil && item.Seal {
			switch state.Decision.Decision {
			case entity.DecisionUnknown, entity.DecisionDeferred:
				state, err = r.RecoverInApp(op, transition, item.Fact, item.Fence, true)
			}
		}
	}
	if err != nil {
		return err
	}
	d := state.Decision
	if d.Decision != entity.DecisionGranted {
		return nil
	}
	if live && transition.won && writer != nil {
		call, stop := context.WithDeadline(ctx, item.LeaseUntil)
		defer stop()
		return r.completeInApp(call, store, writer, item.Fact, worker, state)
	}
	// This read takes the same primary locks as admission. Absence remains
	// unresolved even past expiry. The independent reporter owns durable winners.
	local, err := store.ReadInAppOutcome(op, item.Fact, d)
	if err != nil {
		return safeError(err)
	}
	if validateInApp(d.Binding, local) != nil || !sameDecision(local.Decision, d) {
		return domain.ErrConflict
	}
	if local.Outcome == nil {
		return domain.ErrUnavailable
	}
	return nil
}
