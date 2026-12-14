package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// CommitReminderIntake records delivery obligations and fact aliases in the
// existing receipt/effect/disposition transaction. It does not execute either
// delivery channel. Call only against the Delivery schema or its additive admission extension.
func CommitReminderIntake(ctx context.Context, pool *pgxpool.Pool, fact reminder.LogicalReminder, now time.Time, disposition entity.Disposition, attemptBudget int) (entity.CommitResult, error) {
	if pool == nil || attemptBudget <= 0 {
		return entity.CommitResult{}, domain.ErrUnavailable
	}
	store := NewReminderIntakeStore(pool, fact, attemptBudget)
	return reminder.CommitLogicalReminder(ctx, store, fact, now, disposition)
}

// NewReminderIntakeStore binds one fact's immutable aliases to the existing transaction adapter.
func NewReminderIntakeStore(pool *pgxpool.Pool, fact reminder.LogicalReminder, attemptBudget int) *Store {
	return &Store{Pool: pool, Writer: reminderIntakeWriter{fact: fact, attemptBudget: attemptBudget}}
}

type reminderIntakeWriter struct {
	fact          reminder.LogicalReminder
	attemptBudget int
}

func (w reminderIntakeWriter) WriteSQL(ctx context.Context, tx pgx.Tx, effect entity.Effect) error {
	f := w.fact
	start := f.StartsAt.UTC().Truncate(time.Microsecond)
	remainder := int16(f.StartsAt.Nanosecond() % 1000)
	// Normal and catch-up facts can name the same immutable obligation.
	// Keep the original winner's state, budget, lease and fence on every replay.
	_, err := tx.Exec(ctx, `INSERT INTO public.channel_deliveries
		(id,recipient_id,channel,contest_id,schedule_revision,reminder_id,reminder_kind,
		 starts_at,remind_at,expires_at,state,next_eligible_at,retry_budget,starts_at_submicro_ns)
		VALUES($1,$2,$3,$4,$5,$6,'starting_soon_30m',$7,$8,$7,'pending',$8,$9,$10)
		ON CONFLICT (id) DO NOTHING`,
		effect.TargetID, f.RecipientID, effect.Channel, f.ContestID, f.ScheduleRevision, f.ReminderID,
		start, f.RemindAt.UTC().Truncate(time.Microsecond), w.attemptBudget, remainder)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.ErrConflict
		}
		return domain.ErrUnavailable
	}
	var matches bool
	err = tx.QueryRow(ctx, `SELECT
		recipient_id=$2 AND channel=$3 AND contest_id=$4 AND schedule_revision=$5
		AND reminder_id=$6 AND reminder_kind='starting_soon_30m'
		AND starts_at=$7 AND remind_at=$8 AND expires_at=$7
		AND starts_at_submicro_ns IS NOT DISTINCT FROM $9::smallint
		FROM public.channel_deliveries WHERE id=$1`,
		effect.TargetID, f.RecipientID, effect.Channel, f.ContestID, f.ScheduleRevision, f.ReminderID,
		start, f.RemindAt.UTC().Truncate(time.Microsecond), remainder).Scan(&matches)
	if err != nil {
		return domain.ErrUnavailable
	}
	if !matches {
		return domain.ErrConflict
	}
	_, err = tx.Exec(ctx, `INSERT INTO public.reminder_fact_aliases
		(source,event_id,channel,delivery_id,recipient_id) VALUES($1,$2,$3,$4,$5)`,
		f.Fact.Source, f.Fact.ID, effect.Channel, effect.TargetID, f.RecipientID)
	if err != nil {
		return domain.ErrUnavailable
	}
	return nil
}
