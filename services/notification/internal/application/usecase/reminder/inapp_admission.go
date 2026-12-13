package reminder

import (
	"context"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// FirstInAppAttempt commits a new first attempt or retrieves the original
// undecided attempt. Only the creator may initiate authorization.
type FirstInAppAttempt interface {
	AdmitFirst(context.Context, LogicalReminder, uuid.UUID) (fence entity.Fence, created bool, err error)
}

// BeginInApp returns authority evidence only. Persist it under the same fence
// before any further processing. This method never launches a local effect.
func (r *AttemptRecovery) BeginInApp(ctx context.Context, store FirstInAppAttempt, fact LogicalReminder, owner uuid.UUID) (entity.AttemptState, error) {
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
	b := entity.ReminderBinding{Fence: fence, ReminderID: fact.ReminderID, ContestID: fact.ContestID, RecipientID: fact.RecipientID, ScheduleRevision: fact.ScheduleRevision, StartsAt: fact.StartsAt, Kind: entity.ThirtyMinute, Channel: entity.InApp}
	initial := entity.AttemptState{Decision: entity.ReminderDecision{Binding: b, Decision: entity.DecisionUnknown, Category: entity.RecoveryUnknown}}
	if !created {
		return r.Resolve(ctx, b, initial, false)
	}
	return r.Authorize(ctx, b, initial)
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
