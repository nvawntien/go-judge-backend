package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
)

// ReserveInAppReport advances only the report retry time. The single statement
// commits before the caller contacts Contest. An uncertain response leaves the
// same evidence eligible after the delay, without creating a delivery claim.
func (s InAppAdmission) ReserveInAppReport(ctx context.Context) (reminder.LogicalReminder, bool, error) {
	var empty reminder.LogicalReminder
	if s.Pool == nil {
		return empty, false, domain.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return scanInApp(s.Pool.QueryRow(ctx, `WITH due AS (
 SELECT e.id,a.delivery_id FROM public.attempt_evidence e
 JOIN public.delivery_attempts a ON a.id=e.attempt_id AND a.channel=e.channel
 WHERE current_database()='notification_db' AND NOT pg_is_in_recovery()
 AND current_setting('transaction_read_only')='off'
 AND e.channel='in_app' AND e.report_pending AND e.outcome_revision IS NULL
 AND e.contest_committed_at IS NULL AND e.outcome IN ('effect_committed','effect_not_committed')
 AND (e.report_next_at IS NULL OR e.report_next_at<=statement_timestamp())
 ORDER BY COALESCE(e.report_next_at,e.recorded_at),e.id LIMIT 1 FOR UPDATE OF e SKIP LOCKED
), reserved AS (
 UPDATE public.attempt_evidence e SET report_next_at=clock_timestamp()+interval '10 seconds'
 FROM due WHERE due.id=e.id AND e.report_pending RETURNING due.delivery_id
)
SELECT d.id,d.reminder_id,d.contest_id,d.recipient_id,d.schedule_revision,d.starts_at,
 d.starts_at_submicro_ns,d.remind_at,d.expires_at,r.source,r.event_id,r.event_type,r.subject,r.known_digest,r.occurred_at
 FROM reserved LEFT JOIN public.channel_deliveries d ON d.id=reserved.delivery_id AND d.channel='in_app'
 LEFT JOIN public.reminder_fact_aliases f ON f.delivery_id=d.id AND f.recipient_id=d.recipient_id AND f.channel=d.channel
 LEFT JOIN public.event_receipts r ON r.source=f.source AND r.event_id=f.event_id
 ORDER BY r.event_id LIMIT 1`))
}

// DueInApp reads candidates without holding locks across RPCs. AdmitFirst
// owns the compare-and-set. A competing worker never inherits its fence.
func (s InAppAdmission) DueInApp(ctx context.Context, after uuid.UUID) (reminder.LogicalReminder, bool, error) {
	if s.Pool == nil {
		return reminder.LogicalReminder{}, false, domain.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return scanInApp(s.Pool.QueryRow(ctx, `SELECT d.id,d.reminder_id,d.contest_id,d.recipient_id,d.schedule_revision,d.starts_at,
 d.starts_at_submicro_ns,d.remind_at,d.expires_at,r.source,r.event_id,r.event_type,r.subject,r.known_digest,r.occurred_at
 FROM public.channel_deliveries d
 JOIN public.reminder_fact_aliases f ON f.delivery_id=d.id AND f.recipient_id=d.recipient_id AND f.channel=d.channel
 JOIN public.event_receipts r ON r.source=f.source AND r.event_id=f.event_id
 WHERE current_database()='notification_db' AND NOT pg_is_in_recovery()
 AND current_setting('transaction_read_only')='off'
 AND d.channel='in_app' AND d.state='pending' AND d.fence=0 AND d.owner_id IS NULL
 AND d.retry_budget>0 AND d.next_eligible_at<=statement_timestamp()
 AND d.remind_at<=statement_timestamp() AND d.expires_at>statement_timestamp()
 AND d.id>$1 ORDER BY d.id,r.event_id LIMIT 1`, after))
}
func scanInApp(row pgx.Row, extra ...any) (reminder.LogicalReminder, bool, error) {
	var empty reminder.LogicalReminder
	var fact reminder.LogicalReminder
	var id uuid.UUID
	var digest []byte
	var ns int16
	err := row.Scan(append([]any{&id, &fact.ReminderID, &fact.ContestID, &fact.RecipientID, &fact.ScheduleRevision, &fact.StartsAt,
		&ns, &fact.RemindAt, &fact.ExpiresAt, &fact.Fact.Source, &fact.Fact.ID, &fact.Fact.Type, &fact.Fact.Subject, &digest, &fact.Fact.OccurredAt}, extra...)...)
	if errors.Is(err, pgx.ErrNoRows) {
		return empty, false, nil
	}
	if err != nil {
		return empty, false, domain.ErrUnavailable
	}
	if len(digest) != len(fact.Fact.Digest) || ns < 0 || ns > 999 {
		return empty, false, domain.ErrConflict
	}
	copy(fact.Fact.Digest[:], digest)
	fact.StartsAt = fact.StartsAt.UTC().Add(time.Duration(ns))
	fact.ExpiresAt = fact.ExpiresAt.UTC().Add(time.Duration(ns))
	fact.RemindAt = fact.RemindAt.UTC().Add(time.Duration(ns))
	fact.Fact.OccurredAt = fact.Fact.OccurredAt.UTC()
	expected, err := reminder.InAppDeliveryID(fact)
	if err != nil || id != expected {
		return empty, false, domain.ErrConflict
	}
	return fact, true, nil
}

// UnresolvedInApp scans the first fence only. Closing an expired claim fences
// out the SQL writer and reserves at most one seal intent. A lost seal reply
// leaves the same attempt observable. Never treat the scan as outcome proof.
func (s InAppAdmission) UnresolvedInApp(ctx context.Context, after uuid.UUID) (reminder.InAppPending, bool, error) {
	var item reminder.InAppPending
	if s.Pool == nil {
		return item, false, domain.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	row := s.Pool.QueryRow(ctx, `WITH due AS MATERIALIZED (
 SELECT d.id,d.owner_id,a.id AS attempt,a.decision,d.state,
   LEAST(d.lease_until,d.expires_at)<=statement_timestamp() AS expired
 FROM public.channel_deliveries d
 JOIN public.delivery_attempts a ON a.delivery_id=d.id AND a.channel=d.channel
   AND a.owner_id=d.owner_id AND a.worker_fence=d.fence AND a.recipient_id=d.recipient_id
 WHERE current_database()='notification_db' AND NOT pg_is_in_recovery()
 AND current_setting('transaction_read_only')='off'
 AND d.channel='in_app' AND d.state IN ('claimed','recovering') AND d.fence=1
 AND d.id>$1 AND d.lease_until IS NOT NULL AND d.next_eligible_at<=statement_timestamp()
 AND a.ordinal=1 AND a.predecessor_id IS NULL AND a.launch_intent_at IS NULL
 AND a.starts_at=d.starts_at AND (a.decision IS NULL OR a.decision IN ('deferred_no_grant','granted'))
 AND NOT EXISTS(SELECT FROM public.attempt_evidence WHERE attempt_id=a.id)
 ORDER BY d.id LIMIT 1 FOR UPDATE OF d SKIP LOCKED
), reserved AS (
 UPDATE public.channel_deliveries d SET
 state=CASE WHEN due.expired THEN 'recovering' ELSE d.state END,
 next_eligible_at=CASE WHEN due.expired OR due.decision='granted'
 THEN statement_timestamp()+interval '10 seconds' ELSE d.next_eligible_at END
 FROM due WHERE d.id=due.id
 RETURNING d.*,due.attempt,due.decision,due.expired,
 due.state='claimed' AND due.expired AND due.decision IS DISTINCT FROM 'granted' AS seal
)
SELECT d.id,d.reminder_id,d.contest_id,d.recipient_id,d.schedule_revision,d.starts_at,
 d.starts_at_submicro_ns,d.remind_at,d.expires_at,r.source,r.event_id,r.event_type,r.subject,r.known_digest,r.occurred_at,
 d.attempt,d.owner_id,d.fence,d.lease_until,d.seal,
 d.state='claimed' AND NOT d.expired AND d.decision IS DISTINCT FROM 'granted'
 FROM reserved d JOIN public.reminder_fact_aliases f ON f.delivery_id=d.id
 AND f.recipient_id=d.recipient_id AND f.channel=d.channel
 JOIN public.event_receipts r ON r.source=f.source AND r.event_id=f.event_id ORDER BY r.event_id LIMIT 1`, after)
	fact, ok, err := scanInApp(row, &item.Fence.AttemptID, &item.Fence.OwnerID, &item.Fence.Generation, &item.LeaseUntil, &item.Seal, &item.MayAdvance)
	if !ok || err != nil {
		return item, false, err
	}
	item.Fact = fact
	item.Fence.DeliveryID, err = reminder.InAppDeliveryID(fact)
	return item, err == nil, err
}
