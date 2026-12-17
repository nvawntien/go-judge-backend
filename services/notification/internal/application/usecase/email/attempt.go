package email

import (
	"context"

	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// AttemptAuthority is the subset of the existing Reminder attempt recovery
// used by Email. All calls refer to the same captured attempt.
type AttemptAuthority interface {
	Authorize(context.Context, entity.ReminderBinding, entity.AttemptState) (entity.AttemptState, error)
	Report(context.Context, entity.ReminderBinding, entity.AttemptState, entity.OutcomeEvidence) (entity.AttemptState, error)
}

// ClaimedAttemptStore distinguishes a committed claim without a decision from
// a failed primary read. The binding must match the owning locked rows.
type ClaimedAttemptStore interface {
	outbound.DeliveryStore
	ReadClaimedAttempt(context.Context, entity.ReminderBinding) (entity.AttemptState, error)
}

// ProcessAttempt advances an already claimed binding. A caller must persist
// the returned authoritative report acknowledgement before scheduling a retry.
// This method never allocates a replacement attempt.
func (c Controller) ProcessAttempt(ctx context.Context, authority AttemptAuthority, binding entity.ReminderBinding) (entity.AttemptState, error) {
	store, ok := c.Store.(ClaimedAttemptStore)
	if !ok || authority == nil {
		return entity.AttemptState{}, domain.ErrUnapproved
	}
	if err := ctx.Err(); err != nil {
		return entity.AttemptState{}, err
	}
	local, err := store.ReadClaimedAttempt(ctx, binding)
	if err != nil {
		return entity.AttemptState{}, safe(err)
	}
	if local.Decision.Decision != "" && !EqualBinding(local.Decision.Binding, binding) {
		return entity.AttemptState{}, domain.ErrConflict
	}
	if local.Outcome != nil {
		return authority.Report(ctx, binding, local, *local.Outcome)
	}

	decision := local.Decision
	if decision.Decision == "" || decision.Decision == entity.DecisionDeferred {
		if decision.Decision == "" {
			// The locked primary confirmed a claim without an assessment.
			// Recovery expects an explicit unknown observation bound to it.
			local.Decision = entity.ReminderDecision{
				Binding: binding, Decision: entity.DecisionUnknown, Category: entity.RecoveryUnknown,
			}
		}
		remote, err := authority.Authorize(ctx, binding, local)
		if err != nil {
			return entity.AttemptState{}, safe(err)
		}
		decision = remote.Decision
		if remote.Outcome != nil || !EqualBinding(decision.Binding, binding) || ValidateDecision(decision) != nil {
			return entity.AttemptState{}, domain.ErrConflict
		}
	}

	if decision.Decision != entity.DecisionGranted {
		if err := c.Store.StoreDecisionCAS(ctx, binding.Fence, decision); err != nil {
			return entity.AttemptState{}, safe(err)
		}
		return entity.AttemptState{Decision: decision}, nil
	}
	result, sendErr := c.SendReminder(ctx, decision)
	if !result.Durable {
		if sendErr == nil {
			sendErr = domain.ErrUnavailable
		}
		return entity.AttemptState{}, sendErr
	}

	// Re-observe primary evidence before reporting. An error or cancellation
	// after the SMTP attempt never creates permission to send it again.
	local, err = c.Store.RecoverPrimary(ctx, binding.Fence)
	if err != nil {
		return entity.AttemptState{}, safe(err)
	}
	if local.Outcome == nil || !EqualBinding(local.Decision.Binding, binding) {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	return authority.Report(ctx, binding, local, *local.Outcome)
}
