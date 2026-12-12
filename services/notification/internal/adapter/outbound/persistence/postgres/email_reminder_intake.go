package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// IntakeEmailReminder consumes an accepted typed Reminder fact using the existing
// receipt/effect/disposition transaction. An in-app obligation is not an inbox
// write or an activation of the in-app executor.
func (s *EmailDeliveryCandidate) IntakeEmailReminder(ctx context.Context, input reminder.LogicalReminder, seen time.Time, d entity.Disposition) (entity.CommitResult, error) {
	if s == nil || !s.schema5 {
		return entity.CommitResult{}, domain.ErrUnapproved
	}
	store := Store{Pool: s.Primary, Writer: reminderDeliveryWriter{input}}
	return reminder.CommitLogicalReminder(ctx, &store, input, seen, d)
}

type reminderDeliveryWriter struct{ input reminder.LogicalReminder }

func (w reminderDeliveryWriter) WriteSQL(ctx context.Context, tx pgx.Tx, e entity.Effect) error {
	r := w.input
	start := r.StartsAt.Truncate(time.Microsecond)
	remainder := int16(r.StartsAt.Sub(start) / time.Nanosecond)
	tag, err := tx.Exec(ctx, `INSERT INTO channel_deliveries
 (id,recipient_id,channel,contest_id,schedule_revision,reminder_id,reminder_kind,
 starts_at,remind_at,expires_at,state,next_eligible_at,retry_budget,starts_at_submicro_ns)
 VALUES($1,$2,$3,$4,$5,$6,'starting_soon_30m',$7,$8,$7,'pending',$8,3,$9)
 ON CONFLICT (contest_id,schedule_revision,recipient_id,reminder_kind,channel) DO NOTHING`,
		e.TargetID, e.RecipientID, e.Channel, r.ContestID, r.ScheduleRevision, r.ReminderID,
		start, r.RemindAt.Truncate(time.Microsecond), remainder)
	if err != nil {
		return domain.ErrUnavailable
	}
	if tag.RowsAffected() == 0 {
		var matches bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM channel_deliveries
 WHERE id=$1 AND recipient_id=$2 AND channel=$3 AND contest_id=$4 AND schedule_revision=$5
 AND reminder_id=$6 AND starts_at=$7 AND starts_at_submicro_ns=$8)`,
			e.TargetID, e.RecipientID, e.Channel, r.ContestID, r.ScheduleRevision, r.ReminderID, start, remainder).Scan(&matches)
		if err != nil {
			return domain.ErrUnavailable
		}
		if !matches {
			return domain.ErrConflict
		}
	}
	return emailExec(ctx, tx, `INSERT INTO reminder_fact_aliases(source,event_id,channel,delivery_id,recipient_id)
 VALUES($1,$2,$3,$4,$5)`, r.Fact.Source, r.Fact.ID, e.Channel, e.TargetID, e.RecipientID)
}
