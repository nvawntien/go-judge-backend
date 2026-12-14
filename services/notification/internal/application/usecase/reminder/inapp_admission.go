package reminder

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// FirstInAppAttempt commits a new first attempt or retrieves the original
// attempt. Only the creator may initiate authorization.
type FirstInAppAttempt interface {
	InAppDecisions
	AdmitFirst(context.Context, LogicalReminder, uuid.UUID) (fence entity.Fence, created bool, err error)
}

// InAppDecisions verifies existing attempts without admitting new ones.
type InAppDecisions interface {
	CheckInAppBinding(context.Context, LogicalReminder, entity.ReminderBinding) error
	StoreDecisionCAS(context.Context, entity.Fence, entity.ReminderDecision) error
}

// BeginInApp persists authority evidence and never launches a local effect.
func (r *AttemptRecovery) BeginInApp(ctx context.Context, store FirstInAppAttempt, fact LogicalReminder, owner uuid.UUID) (entity.AttemptState, error) {
	return r.beginInApp(ctx, store, fact, owner, false)
}

func (r *AttemptRecovery) beginInApp(ctx context.Context, store FirstInAppAttempt, fact LogicalReminder, owner uuid.UUID, freshOnly bool) (entity.AttemptState, error) {
	if r == nil || r.authority == nil || store == nil {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return entity.AttemptState{}, err
	}
	delivery, err := InAppDeliveryID(fact)
	if err != nil || owner == uuid.Nil {
		return entity.AttemptState{}, domain.ErrConflict
	}
	fence, created, err := store.AdmitFirst(ctx, fact, owner)
	if err != nil {
		return entity.AttemptState{}, safeError(err)
	}
	if fence.Generation != 1 || (created && fence.OwnerID != owner) || fence.DeliveryID != delivery {
		return entity.AttemptState{}, domain.ErrConflict
	}
	if freshOnly && !created {
		return entity.AttemptState{}, domain.ErrStaleFence
	}
	return r.decideInApp(ctx, store, fact, fence, created, false)
}

// RecoverInApp never creates an attempt. A seal is an explicit Contest
// operation. Its reply can be the grant that won the race.
func (r *AttemptRecovery) RecoverInApp(ctx context.Context, store InAppDecisions, fact LogicalReminder, fence entity.Fence, seal bool) (entity.AttemptState, error) {
	if r == nil || r.authority == nil || store == nil {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	id, err := InAppDeliveryID(fact)
	if err != nil || fence.Generation != 1 || fence.DeliveryID != id {
		return entity.AttemptState{}, domain.ErrConflict
	}
	return r.decideInApp(ctx, store, fact, fence, false, seal)
}

func (r *AttemptRecovery) decideInApp(ctx context.Context, store InAppDecisions, fact LogicalReminder, fence entity.Fence, created, seal bool) (entity.AttemptState, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	b := entity.ReminderBinding{Fence: fence, ReminderID: fact.ReminderID, ContestID: fact.ContestID,
		RecipientID: fact.RecipientID, ScheduleRevision: fact.ScheduleRevision, StartsAt: fact.StartsAt,
		Kind: entity.ThirtyMinute, Channel: entity.InApp}
	if ValidateBinding(b) != nil {
		return entity.AttemptState{}, domain.ErrConflict
	}
	initial := entity.AttemptState{Decision: entity.ReminderDecision{Binding: b, Decision: entity.DecisionUnknown, Category: entity.RecoveryUnknown}}
	var state entity.AttemptState
	var err error
	if created {
		state, err = r.Authorize(ctx, b, initial)
	} else {
		if err = store.CheckInAppBinding(ctx, fact, b); err != nil {
			return entity.AttemptState{}, safeError(err)
		}
		state, err = r.Resolve(ctx, b, initial, seal)
	}
	if err != nil {
		return entity.AttemptState{}, err
	}
	if state.Outcome != nil {
		return entity.AttemptState{}, domain.ErrConflict
	} // Local outcome recovery owns this path.
	if err = store.StoreDecisionCAS(ctx, fence, state.Decision); err != nil {
		return entity.AttemptState{}, safeError(err)
	}
	return state, nil
}

// InAppDeliveryID derives the logical target from the original fact, even
// after expiry. Only the locked primary can admit new work.
func InAppDeliveryID(fact LogicalReminder) (uuid.UUID, error) {
	plan, err := PlanLogicalReminder(fact, fact.Fact.OccurredAt)
	if err == nil {
		for _, e := range plan.Effects {
			if e.Channel == string(entity.InApp) {
				return e.TargetID, nil
			}
		}
	}
	return uuid.Nil, domain.ErrConflict
}
