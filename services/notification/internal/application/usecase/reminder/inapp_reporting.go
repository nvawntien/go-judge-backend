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
	if state.Outcome == nil || !effectOutcome(state.Outcome.Outcome) || ValidateAuthorityState(b, state) != nil {
		return entity.AttemptState{}, true, domain.ErrConflict
	}
	if err = sink.AcknowledgeInApp(ctx, state); err != nil {
		return entity.AttemptState{}, true, safeError(err)
	}
	return state, false, nil
}

// InAppReportStore never admits a delivery. Both reads must bind the original
// source alias on the owning primary. No transaction spans a Contest RPC.
type InAppReportStore interface {
	InAppAcknowledgements
	OutcomeFence(context.Context, LogicalReminder) (entity.Fence, error)
	ReadInAppOutcome(context.Context, LogicalReminder, entity.ReminderDecision) (entity.AttemptState, error)
}

// ResumeInAppReport rehydrates the original grant after a process restart.
// It returns only an error so no observed grant can escape as execution authority.
func (r *AttemptRecovery) ResumeInAppReport(ctx context.Context, store InAppReportStore, fact LogicalReminder) error {
	if r == nil || r.authority == nil || store == nil {
		return domain.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	id, err := InAppDeliveryID(fact)
	if err != nil {
		return err
	}
	f, err := store.OutcomeFence(ctx, fact)
	if err != nil {
		return safeError(err)
	}
	if f.DeliveryID != id || f.Generation != 1 {
		return domain.ErrStaleFence
	}
	b := entity.ReminderBinding{Fence: f, ReminderID: fact.ReminderID, ContestID: fact.ContestID, RecipientID: fact.RecipientID, ScheduleRevision: fact.ScheduleRevision, StartsAt: fact.StartsAt, Kind: entity.ThirtyMinute, Channel: entity.InApp}
	initial := entity.AttemptState{Decision: entity.ReminderDecision{Binding: b, Decision: entity.DecisionUnknown, Category: entity.RecoveryUnknown}}
	observed, err := r.Resolve(ctx, b, initial, false)
	if err != nil {
		return err
	}
	if observed.Decision.Decision != entity.DecisionGranted {
		return domain.ErrConflict
	}
	local, err := store.ReadInAppOutcome(ctx, fact, observed.Decision)
	if err != nil {
		return safeError(err)
	}
	if validateInApp(b, local) != nil || !sameDecision(local.Decision, observed.Decision) || local.Outcome == nil || !effectOutcome(local.Outcome.Outcome) {
		return domain.ErrConflict
	}
	if observed.Outcome != nil {
		observed, err = reconcile(b, local, observed)
	} else if local.Outcome.OutcomeRevision > 0 {
		// A concurrent acknowledgement may have overtaken the remote read.
		// Never re-report or regress it on the strength of that older snapshot.
		return domain.ErrUnavailable
	} else {
		observed, err = r.Report(ctx, b, local, *local.Outcome)
	}
	if err != nil {
		return err
	}
	if err = store.AcknowledgeInApp(ctx, observed); err != nil {
		return safeError(err)
	}
	return nil
}

func effectOutcome(o entity.Outcome) bool {
	return o == entity.EffectCommitted || o == entity.EffectNotCommitted
}
