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
