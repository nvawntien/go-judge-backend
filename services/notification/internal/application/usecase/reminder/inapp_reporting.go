package reminder

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type InAppReevaluation interface {
	InAppDecisions
	ReserveReevaluation(context.Context, entity.ReminderDecision) error
}

// ReevaluateInApp is for the original live worker, never a takeover. The
// authoritative observation may already contain the winner of a seal race.
func (r *AttemptRecovery) ReevaluateInApp(ctx context.Context, store InAppReevaluation, fact LogicalReminder, f entity.Fence, worker uuid.UUID) (entity.AttemptState, error) {
	if worker == uuid.Nil || worker != f.OwnerID {
		return entity.AttemptState{}, domain.ErrStaleFence
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	current, err := r.RecoverInApp(ctx, store, fact, f, false)
	if err != nil || current.Decision.Decision != entity.DecisionDeferred {
		return current, err
	}
	if err = store.ReserveReevaluation(ctx, current.Decision); err != nil {
		if err == domain.ErrDeadline {
			return entity.AttemptState{}, domain.ErrDeadline
		}
		return entity.AttemptState{}, safeError(err)
	}
	next, err := r.Authorize(ctx, current.Decision.Binding, current)
	if err != nil {
		return entity.AttemptState{}, err
	}
	if next.Outcome != nil {
		return entity.AttemptState{}, domain.ErrConflict
	}
	if err = store.StoreDecisionCAS(ctx, f, next.Decision); err != nil {
		return entity.AttemptState{}, safeError(err)
	}
	return next, nil
}

type InAppAcknowledgements interface {
	AcknowledgeInApp(context.Context, entity.AttemptState) error
}

// ReportAndAcknowledge never creates an outcome. On an uncertain acknowledgement,
// restart from the primary so a committed report need not be sent again.
func (r *InAppRecovery) ReportAndAcknowledge(ctx context.Context, sink InAppAcknowledgements, b entity.ReminderBinding, durable entity.AttemptState) (entity.AttemptState, bool, error) {
	if sink == nil {
		return entity.AttemptState{}, true, domain.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	state, pending, err := r.RecoverAndReport(ctx, b, durable)
	if err != nil || pending {
		return state, true, err
	}
	if state.Outcome == nil || state.Outcome.Outcome != entity.EffectCommitted || ValidateAuthorityState(b, state) != nil {
		return entity.AttemptState{}, true, domain.ErrConflict
	}
	if err = sink.AcknowledgeInApp(ctx, state); err != nil {
		return entity.AttemptState{}, true, safeError(err)
	}
	return state, false, nil
}
