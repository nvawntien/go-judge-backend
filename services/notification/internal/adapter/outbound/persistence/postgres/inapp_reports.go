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
func scanInApp(row pgx.Row) (reminder.LogicalReminder, bool, error) {
	var empty reminder.LogicalReminder
	var fact reminder.LogicalReminder
	var id uuid.UUID
	var digest []byte
	var ns int16
	err := row.Scan(&id, &fact.ReminderID, &fact.ContestID, &fact.RecipientID, &fact.ScheduleRevision, &fact.StartsAt,
		&ns, &fact.RemindAt, &fact.ExpiresAt, &fact.Fact.Source, &fact.Fact.ID, &fact.Fact.Type, &fact.Fact.Subject, &digest, &fact.Fact.OccurredAt)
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
