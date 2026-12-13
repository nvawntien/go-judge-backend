package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

var _ reminder.InAppReevaluation = InAppAdmission{}
var _ reminder.InAppAcknowledgements = InAppAdmission{}

// ReserveReevaluation enforces one durable backoff across competing callers.
// Use the primary clock after the lock wait. A deferral never creates a new
// attempt, extends the lease or resets the delivery budget.
func (s InAppAdmission) ReserveReevaluation(ctx context.Context, d entity.ReminderDecision) error {
	if d.Decision != entity.DecisionDeferred || reminder.ValidateAuthorityState(d.Binding, entity.AttemptState{Decision: d}) != nil {
		return domain.ErrConflict
	}
	f := d.Binding.Fence
	return s.withAttempt(ctx, d.Binding, func(tx pgx.Tx) error {
		var now, eligible, expires, lease time.Time
		err := tx.QueryRow(ctx, `SELECT clock_timestamp(),d.next_eligible_at,d.expires_at,d.lease_until
 FROM public.channel_deliveries d JOIN public.delivery_attempts a ON a.delivery_id=d.id
 WHERE d.id=$1 AND d.state='claimed' AND a.id=$2
 AND a.decision='deferred_no_grant' AND a.decision_revision=$3`, f.DeliveryID, f.AttemptID, d.Revision).Scan(&now, &eligible, &expires, &lease)
		if err != nil {
			return admissionError(err)
		}
		if !now.Before(lease) || !now.Before(expires) || now.Before(eligible) || now.Before(d.ObservedAt) || (d.RetryAfter != nil && now.Before(*d.RetryAfter)) {
			return domain.ErrDeadline
		}
		tag, err := tx.Exec(ctx, `UPDATE public.channel_deliveries
 SET next_eligible_at=LEAST(expires_at,$2::timestamptz+interval '1 second')
 WHERE id=$1 AND clock_timestamp()<LEAST(lease_until,expires_at)`, f.DeliveryID, now)
		if err != nil {
			return domain.ErrUnavailable
		}
		if tag.RowsAffected() != 1 {
			return domain.ErrDeadline
		}
		return nil
	})
}

// AcknowledgeInApp updates only the previously committed winner. PostgreSQL
// rechecks the evidence predicate after a competing update. An identical
// acknowledgement may be replayed, but a different one cannot overwrite it.
func (s InAppAdmission) AcknowledgeInApp(ctx context.Context, state entity.AttemptState) error {
	if s.Pool == nil {
		return domain.ErrUnavailable
	}
	d, o := state.Decision, state.Outcome
	b := d.Binding
	f := b.Fence
	if b.Channel != entity.InApp || b.PredecessorID != uuid.Nil || f.Generation != 1 ||
		o == nil || (o.Outcome != entity.EffectCommitted && o.Outcome != entity.EffectNotCommitted) || reminder.ValidateAuthorityState(b, state) != nil {
		return domain.ErrConflict
	}
	g := d.Grant
	if !d.ObservedAt.Equal(g.AuthorizedAt) || g.AuthorizedAt.Nanosecond()%1000 != 0 ||
		o.RecordedAt.Nanosecond()%1000 != 0 || o.ContestCommittedAt.Nanosecond()%1000 != 0 {
		return domain.ErrConflict
	}
	tag, err := s.Pool.Exec(ctx, `UPDATE public.attempt_evidence e
 SET report_pending=false,report_next_at=NULL,outcome_revision=$1,contest_committed_at=$2
 FROM public.delivery_attempts a
 JOIN public.channel_deliveries d ON d.id=a.delivery_id AND d.channel=a.channel
 LEFT JOIN public.inbox_items i ON i.delivery_id=d.id
 WHERE current_database()='notification_db' AND NOT pg_is_in_recovery()
 AND current_setting('transaction_read_only')='off'
 AND d.id=$3 AND a.id=$4 AND d.owner_id=$5 AND a.owner_id=d.owner_id
 AND d.recipient_id=$6 AND d.contest_id=$7 AND d.schedule_revision=$8 AND d.reminder_id=$9
 AND d.starts_at=$10 AND d.starts_at_submicro_ns=$11 AND a.starts_at=d.starts_at
 AND d.fence=1 AND a.worker_fence=d.fence AND a.ordinal=1 AND a.predecessor_id IS NULL
 AND d.state=$18 AND a.recipient_id=d.recipient_id AND a.launch_intent_at IS NULL AND d.channel='in_app' AND d.reminder_kind='starting_soon_30m'
 AND a.decision='granted' AND a.decision_revision=$12 AND a.authorization_id=$13
 AND a.authorized_at=$14 AND a.not_after=$15
 AND e.id=$16 AND e.recorded_at=$17 AND e.outcome=d.state
 AND e.attempt_id=a.id AND e.decision_revision=a.decision_revision AND e.channel=a.channel
 AND e.authorization_id=a.authorization_id
 AND ((e.outcome='effect_committed' AND e.inbox_id=i.id AND i.attempt_id=a.id
       AND i.kind='contest_starting_soon' AND i.authorization_id=e.authorization_id)
   OR (e.outcome='effect_not_committed' AND e.inbox_id IS NULL AND i.id IS NULL))
 AND ((e.report_pending AND e.outcome_revision IS NULL AND e.contest_committed_at IS NULL)
 OR (NOT e.report_pending AND e.outcome_revision=$1 AND e.contest_committed_at=$2))`,
		o.OutcomeRevision, o.ContestCommittedAt, f.DeliveryID, f.AttemptID, f.OwnerID, b.RecipientID, b.ContestID,
		b.ScheduleRevision, b.ReminderID, b.StartsAt.UTC().Truncate(time.Microsecond), int16(b.StartsAt.Nanosecond()%1000),
		d.Revision, g.ID, g.AuthorizedAt, g.NotAfter.UTC().Truncate(time.Microsecond), o.ID, o.RecordedAt, string(o.Outcome))
	if err != nil {
		return domain.ErrUnavailable
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrStaleFence
	}
	return nil
}

var _ reminder.InAppReportStore = InAppAdmission{}

// OutcomeFence looks up an existing terminal attempt only. A committed
// transaction is required even for this read before crossing the RPC boundary.
func (s InAppAdmission) OutcomeFence(ctx context.Context, fact reminder.LogicalReminder) (entity.Fence, error) {
	if s.Pool == nil {
		return entity.Fence{}, domain.ErrUnavailable
	}
	id, err := reminder.InAppDeliveryID(fact)
	if err != nil {
		return entity.Fence{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return entity.Fence{}, domain.ErrUnavailable
	}
	defer rollback(tx)
	state, err := lockInAppDelivery(ctx, tx, fact, id)
	if err != nil {
		return entity.Fence{}, err
	}
	if state != "effect_committed" && state != "effect_not_committed" {
		return entity.Fence{}, domain.ErrConflict
	}
	f := entity.Fence{DeliveryID: id, Generation: 1}
	err = tx.QueryRow(ctx, `SELECT a.id,a.owner_id FROM public.delivery_attempts a
 JOIN public.channel_deliveries d ON d.id=a.delivery_id AND d.channel=a.channel
 JOIN public.attempt_evidence e ON e.attempt_id=a.id AND e.channel=a.channel
 WHERE d.id=$1 AND d.channel='in_app' AND d.state=e.outcome
 AND d.fence=1 AND a.worker_fence=d.fence AND a.owner_id=d.owner_id
 AND a.recipient_id=d.recipient_id AND a.starts_at=d.starts_at
 AND a.ordinal=1 AND a.predecessor_id IS NULL AND a.launch_intent_at IS NULL
 AND a.decision='granted' AND a.authorization_id=e.authorization_id
 AND a.decision_revision=e.decision_revision FOR UPDATE OF a`, id).Scan(&f.AttemptID, &f.OwnerID)
	if err != nil {
		return entity.Fence{}, admissionError(err)
	}
	if tx.Commit(ctx) != nil || ctx.Err() != nil {
		return entity.Fence{}, domain.ErrUnavailable
	}
	return f, nil
}

func (s InAppAdmission) ReadInAppOutcome(ctx context.Context, fact reminder.LogicalReminder, d entity.ReminderDecision) (entity.AttemptState, error) {
	reader, err := NewInAppPrimaryReader(s.Pool, fact, d)
	if err != nil {
		return entity.AttemptState{}, err
	}
	return reader.RecoverPrimary(ctx, d.Binding.Fence)
}
