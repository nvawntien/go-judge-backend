package reminder

import (
	"context"
	"time"

	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// InAppPrimary is the read-only subset of outbound.DeliveryStore. Recovery
// does not need claim, launch, retry or write access.
type InAppPrimary interface {
	RecoverPrimary(context.Context, entity.Fence) (entity.AttemptState, error)
}

// InAppRecovery observes an existing attempt; it never allocates or replays an
// effect. Store must be the owning fenced PRIMARY, not a replica or cached read.
// A missing outcome cannot prove rollback or safe replacement: it is RECOVERING.
type InAppRecovery struct {
	store   InAppPrimary
	reports *AttemptRecovery
}

func NewInAppRecovery(store InAppPrimary, authority outbound.ReminderAuthority) *InAppRecovery {
	return &InAppRecovery{store: store, reports: NewAttemptRecovery(authority)}
}

// Recover returns recovering=true whenever primary has no conclusively recorded
// local outcome, including an expired grant. A positively recovered outcome is
// audit evidence; it cannot reopen execution after its authorization deadline.
func (r *InAppRecovery) Recover(ctx context.Context, b entity.ReminderBinding, durable entity.AttemptState) (state entity.AttemptState, recovering bool, err error) {
	if err = ctx.Err(); err != nil {
		return entity.AttemptState{}, true, err
	}
	if validateInApp(b, durable) != nil {
		return entity.AttemptState{}, true, domain.ErrConflict
	}
	if r == nil || r.store == nil {
		return entity.AttemptState{}, true, domain.ErrUnavailable
	}
	call, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	primary, err := r.store.RecoverPrimary(call, b.Fence)
	if call.Err() != nil {
		return entity.AttemptState{}, true, call.Err()
	}
	if err != nil {
		return entity.AttemptState{}, true, safeError(err)
	}
	if validateInApp(b, primary) != nil {
		return entity.AttemptState{}, true, domain.ErrConflict
	}
	old, next := durable.Decision, primary.Decision
	if next.Revision < old.Revision {
		return entity.AttemptState{}, true, domain.ErrUnavailable
	}
	if (terminal(old.Decision) || next.Revision == old.Revision) && !sameDecision(old, next) {
		return entity.AttemptState{}, true, domain.ErrConflict
	}
	if durable.Outcome != nil {
		if primary.Outcome == nil {
			return entity.AttemptState{}, true, domain.ErrUnavailable
		}
		if !sameLocalOutcome(*durable.Outcome, *primary.Outcome) || (durable.Outcome.OutcomeRevision > 0 && !sameOutcome(*durable.Outcome, *primary.Outcome)) {
			return entity.AttemptState{}, true, domain.ErrConflict
		}
	}
	return clone(primary), primary.Outcome == nil, nil
}

// RecoverAndReport reports only already durable primary evidence. Lost report
// replies use accepted same-attempt recovery; no timeout creates NO_EFFECT proof.
// Caller must CAS-persist returned remote evidence before acting on it.
func (r *InAppRecovery) RecoverAndReport(ctx context.Context, b entity.ReminderBinding, durable entity.AttemptState) (entity.AttemptState, bool, error) {
	operation, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	state, recovering, err := r.Recover(operation, b, durable)
	if err != nil || recovering {
		return state, recovering, err
	}
	if state.Outcome.OutcomeRevision > 0 {
		return state, false, nil
	}
	reported, err := r.reports.Report(operation, b, state, *state.Outcome)
	if err != nil {
		return state, false, err
	}
	return reported, false, nil
}

func validateInApp(b entity.ReminderBinding, s entity.AttemptState) error {
	if b.Channel != entity.InApp || ValidateBinding(b) != nil || validateState(b, s, false) != nil {
		return domain.ErrConflict
	}
	return nil
}

// ExecuteInApp validates local admission but deliberately remains disabled. The
// frozen DeadlineBarrier returns a duration, not an enforceable physical COMMIT
// barrier or a bounded primary/fence recovery proof. Calling CommitAuthorized on
// this evidence would violate ADR-0014 even with a successful fake, context
// deadline, statement_timeout or local clock check. No launch intent is written.
// A reviewed physical-deadline adapter/contract is required before enabling it.
func ExecuteInApp(ctx context.Context, b entity.ReminderBinding, durable entity.AttemptState, now time.Time, barrier outbound.DeadlineBarrier, executor outbound.InAppExecutor) (entity.OutcomeEvidence, error) {
	if err := ctx.Err(); err != nil {
		return entity.OutcomeEvidence{}, err
	}
	if validateInApp(b, durable) != nil {
		return entity.OutcomeEvidence{}, domain.ErrConflict
	}
	if durable.Outcome != nil {
		return entity.OutcomeEvidence{}, domain.ErrConflict
	}
	if durable.Decision.Decision != entity.DecisionGranted || durable.Decision.Grant == nil {
		return entity.OutcomeEvidence{}, domain.ErrUnapproved
	}
	grant := durable.Decision.Grant
	// Grant validation already bounds NotAfter by the captured StartsAt.
	cutoff := grant.NotAfter
	if deadline, ok := ctx.Deadline(); ok && deadline.Before(cutoff) {
		cutoff = deadline
	}
	if !timestamp(now) || now.Before(grant.AuthorizedAt) || !now.Before(cutoff) {
		return entity.OutcomeEvidence{}, domain.ErrDeadline
	}
	if barrier == nil || executor == nil {
		return entity.OutcomeEvidence{}, domain.ErrUnavailable
	}
	bounded, stop := context.WithDeadline(ctx, cutoff)
	defer stop()
	call, cancel := context.WithTimeout(bounded, 2*time.Second)
	defer cancel()
	if err := call.Err(); err != nil {
		return entity.OutcomeEvidence{}, err
	}
	remaining, err := barrier.Admit(call, cutoff)
	if call.Err() != nil {
		return entity.OutcomeEvidence{}, call.Err()
	}
	if err != nil {
		return entity.OutcomeEvidence{}, safeError(err)
	}
	if remaining <= 0 {
		return entity.OutcomeEvidence{}, domain.ErrDeadline
	}
	// Even a positive duration is not authority to commit. Do not call executor.
	return entity.OutcomeEvidence{}, domain.ErrUnapproved
}
