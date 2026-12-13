package reminder

import (
	"context"
	"math"
	"strconv"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// LogicalReminder is the typed known-field projection of an already decoded
// starting-soon fact. Normal and catch-up deliveries deliberately have no
// separate trigger kind. A source adapter must use the accepted event decoder.
type LogicalReminder struct {
	Fact                               entity.Fact
	ReminderID, ContestID, RecipientID uuid.UUID
	ScheduleRevision                   int64
	StartsAt, RemindAt, ExpiresAt      time.Time
}

// LogicalPlan describes durable channel obligations, never inbox insertion or
// permission to execute. Every obligation still needs its own Contest attempt.
// Neither this plan nor a newer event locally revokes an existing immutable grant.
type LogicalPlan struct {
	Reminder LogicalReminder
	Effects  []entity.Effect
}

// PlanLogicalReminder performs no persistence or remote authorization. Expired
// facts have no new obligations. No current Contest revision is inferred from
// event arrival order: fresh authorization owns stale-revision rejection.
func PlanLogicalReminder(r LogicalReminder, now time.Time) (LogicalPlan, error) {
	if err := validateLogicalReminder(r); err != nil || !timestamp(now) {
		return LogicalPlan{}, domain.ErrConflict
	}
	plan := LogicalPlan{Reminder: r}
	if !now.Before(r.ExpiresAt) {
		return plan, nil
	}
	// Before the original trigger, neither a replay nor a clock observation may
	// bring a channel obligation forward.
	if now.Before(r.RemindAt) {
		return LogicalPlan{}, domain.ErrDeadline
	}
	root := r.ContestID.String() + "/" + strconv.FormatInt(r.ScheduleRevision, 10) + "/" + r.RecipientID.String() + "/" + string(entity.ThirtyMinute)
	for _, channel := range []entity.Channel{entity.InApp, entity.Email} {
		key := root + "/" + string(channel)
		plan.Effects = append(plan.Effects, entity.Effect{
			RecipientID: r.RecipientID,
			TargetID:    uuid.NewSHA1(uuid.NameSpaceOID, []byte("astracode.notification.reminder/"+key)),
			Channel:     string(channel), Kind: entity.ContestStartingSoon, LogicalKey: key,
			Reference: entity.Reference{ContestID: r.ContestID, ScheduleRevision: r.ScheduleRevision, StartsAt: r.StartsAt},
		})
	}
	return plan, nil
}

func validateLogicalReminder(r LogicalReminder) error {
	for _, id := range []uuid.UUID{r.Fact.ID, r.ReminderID, r.ContestID, r.RecipientID} {
		if id == uuid.Nil {
			return domain.ErrConflict
		}
	}
	if r.Fact.Source != "astracode/contest-service" || r.Fact.Type != "astracode.contest.starting-soon.v1" || r.Fact.Subject != r.ContestID.String() || r.Fact.Digest == ([32]byte{}) || r.ScheduleRevision <= 0 || !timestamp(r.StartsAt) || !timestamp(r.RemindAt) || !timestamp(r.ExpiresAt) || !timestamp(r.Fact.OccurredAt) || !r.RemindAt.Equal(r.StartsAt.Add(-30*time.Minute)) || !r.ExpiresAt.Equal(r.StartsAt) || r.Fact.OccurredAt.Before(r.RemindAt) || !r.Fact.OccurredAt.Before(r.ExpiresAt) {
		return domain.ErrConflict
	}
	return nil
}

// CommitLogicalReminder commits a freshly validated plan through the existing
// atomic UOW. It returns only after durable success; on any error the consumer
// MUST hold this observed position. The existing generation-fenced Frontier is
// the sole offset authority: call Durable only after this function succeeds.
// Observe, Acknowledge and rebalance cancellation remain inbound responsibilities.
//
// This dormant source requires a reviewed reminder-owning UOW writer. The base
// Effect value does not carry ReminderID or source/event alias identity, so the
// current generic EffectWriter cannot by itself persist complete alias bindings.
// No production writer or listener is installed by this application helper.
func CommitLogicalReminder(ctx context.Context, uow outbound.EffectUnitOfWork, r LogicalReminder, now time.Time, disposition entity.Disposition) (entity.CommitResult, error) {
	if err := ctx.Err(); err != nil {
		return entity.CommitResult{}, err
	}
	if uow == nil {
		return entity.CommitResult{}, domain.ErrUnavailable
	}
	plan, err := PlanLogicalReminder(r, now)
	if err != nil {
		return entity.CommitResult{}, err
	}
	if disposition.Category != "completed" || disposition.Position.Topic != "astracode.contest.events" || disposition.Position.Partition < 0 || disposition.Position.Offset < 0 || disposition.Position.Offset == math.MaxInt64 || disposition.Digest == ([32]byte{}) || !timestamp(disposition.SeenAt) {
		return entity.CommitResult{}, domain.ErrConflict
	}
	result, err := uow.ApplyFactOnce(ctx, r.Fact, plan.Effects, disposition)
	if err != nil {
		return entity.CommitResult{}, safeError(err)
	}
	// Cancellation after an uncertain COMMIT must not advertise durable success.
	// Replay of the same immutable receipt recovers it without replacement IDs.
	if err := ctx.Err(); err != nil {
		return entity.CommitResult{}, err
	}
	return result, nil
}
