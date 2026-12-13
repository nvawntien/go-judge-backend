package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type InAppAdmission struct{ Pool *pgxpool.Pool }

var _ reminder.FirstInAppAttempt = InAppAdmission{}

func (s InAppAdmission) AdmitFirst(ctx context.Context, fact reminder.LogicalReminder, owner uuid.UUID) (entity.Fence, bool, error) {
	if s.Pool == nil {
		return entity.Fence{}, false, domain.ErrUnavailable
	}
	delivery, err := reminder.InAppDeliveryID(fact)
	if err != nil || owner == uuid.Nil {
		return entity.Fence{}, false, domain.ErrConflict
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return entity.Fence{}, false, domain.ErrUnavailable
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	return admitFirstLocked(ctx, tx, fact, delivery, owner)
}

func admitFirstLocked(ctx context.Context, tx pgx.Tx, fact reminder.LogicalReminder, id, owner uuid.UUID) (entity.Fence, bool, error) {
	state, err := lockInAppDelivery(ctx, tx, fact, id)
	if err != nil {
		return entity.Fence{}, false, err
	}
	// Use a fresh statement after the lock wait for both the clock and the
	// previous transaction's attempt. An expired lease never resets the fence.
	f := entity.Fence{DeliveryID: id, Generation: 1}
	switch state {
	case "pending":
		attempt, genErr := uuid.NewRandom()
		if genErr != nil {
			return entity.Fence{}, false, domain.ErrUnavailable
		}
		err = tx.QueryRow(ctx, `WITH now_at AS MATERIALIZED (SELECT clock_timestamp() AS at),
 claimed AS (UPDATE public.channel_deliveries d
 SET state='claimed',fence=1,owner_id=$2,retry_budget=retry_budget-1,
 lease_until=least(expires_at,at+interval '30 seconds')
 FROM now_at WHERE d.id=$1 AND channel='in_app' AND state='pending' AND fence=0
 AND owner_id IS NULL AND retry_budget>0 AND next_eligible_at<=at AND remind_at<=at AND at<expires_at
 AND NOT EXISTS (SELECT 1 FROM public.delivery_attempts WHERE delivery_id=d.id)
 RETURNING d.*)
 INSERT INTO public.delivery_attempts(id,delivery_id,recipient_id,channel,ordinal,worker_fence,owner_id,starts_at)
 SELECT $3,id,recipient_id,channel,1,fence,owner_id,starts_at FROM claimed RETURNING id,owner_id`, id, owner, attempt).Scan(&f.AttemptID, &f.OwnerID)
	case "claimed", "recovering":
		err = tx.QueryRow(ctx, `SELECT a.id,a.owner_id FROM public.delivery_attempts a
 JOIN public.channel_deliveries d ON d.id=a.delivery_id
 WHERE d.id=$1 AND d.fence=1 AND a.worker_fence=d.fence AND a.owner_id=d.owner_id
 AND a.ordinal=1 AND a.predecessor_id IS NULL AND a.starts_at=d.starts_at
 AND a.launch_intent_at IS NULL
 AND NOT EXISTS (SELECT 1 FROM public.attempt_evidence WHERE attempt_id=a.id)
 FOR UPDATE OF a`, id).Scan(&f.AttemptID, &f.OwnerID)
	default:
		return entity.Fence{}, false, domain.ErrStaleFence
	}
	if err != nil {
		return entity.Fence{}, false, admissionError(err)
	}
	if tx.Commit(ctx) != nil {
		return entity.Fence{}, false, domain.ErrUnavailable
	}
	return f, state == "pending", nil
}

func admissionError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrStaleFence
	}
	return domain.ErrUnavailable
}

func lockInAppDelivery(ctx context.Context, tx pgx.Tx, fact reminder.LogicalReminder, id uuid.UUID) (string, error) {
	var state string
	err := tx.QueryRow(ctx, `SELECT d.state FROM public.channel_deliveries d
 JOIN public.reminder_fact_aliases a ON a.delivery_id=d.id AND a.channel=d.channel
 JOIN public.event_receipts r USING(source,event_id)
 JOIN public.effect_receipts x ON x.source=a.source AND x.event_id=a.event_id
 AND x.target_id=d.id AND x.recipient_id=d.recipient_id AND x.effect_kind=d.channel
 WHERE current_database()='notification_db' AND NOT pg_is_in_recovery()
 AND current_setting('transaction_read_only')='off'
 AND d.id=$1 AND d.channel='in_app' AND d.contest_id=$2 AND d.recipient_id=$3
 AND d.schedule_revision=$4 AND d.reminder_id=$5 AND d.reminder_kind='starting_soon_30m'
 AND d.starts_at=$6 AND d.starts_at_submicro_ns=$7 AND a.event_id=$8
 AND a.source='astracode/contest-service' AND r.known_digest=$9
 AND r.event_type='astracode.contest.starting-soon.v1' AND r.subject=$10
 FOR UPDATE OF d`, id, fact.ContestID, fact.RecipientID, fact.ScheduleRevision, fact.ReminderID,
		fact.StartsAt.UTC().Truncate(time.Microsecond), int16(fact.StartsAt.Nanosecond()%1000), fact.Fact.ID, fact.Fact.Digest[:], fact.ContestID.String()).Scan(&state)
	if err != nil {
		return "", admissionError(err)
	}
	return state, nil
}
