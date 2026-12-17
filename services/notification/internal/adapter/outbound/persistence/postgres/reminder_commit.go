package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
)

// stagedInAppEffect has deliberately no Commit operation. ADR-0014 requires
// a physical commit barrier that ordinary pgx transactions cannot supply.
// Both the staged fixture and serialized admission use its rollback-only path.
type stagedInAppEffect struct {
	tx interface {
		rowQuerier
		Rollback(context.Context) error
	}
	reader *InAppPrimaryReader
	fact   reminder.LogicalReminder
}

// lockEffect serializes with intake and any first-attempt writer. Always
// recheck absence in a fresh statement after acquiring the row locks.
func (r *InAppPrimaryReader) lockEffect(ctx context.Context, tx pgx.Tx, fact reminder.LogicalReminder) error {
	d := r.decision
	b := d.Binding
	f := b.Fence
	if f.Generation != 1 || b.PredecessorID != uuid.Nil || fact.Fact.ID != r.event || fact.Fact.Digest != r.digest ||
		fact.RecipientID != b.RecipientID || fact.ContestID != b.ContestID || fact.ReminderID != b.ReminderID ||
		fact.ScheduleRevision != b.ScheduleRevision || !fact.StartsAt.Equal(b.StartsAt) {
		return domain.ErrConflict
	}
	id, err := reminder.InAppDeliveryID(fact)
	if err != nil || id != f.DeliveryID {
		return domain.ErrConflict
	}
	var ok bool
	err = tx.QueryRow(ctx, `SELECT true FROM public.recipient_state WHERE recipient_id=$1 FOR UPDATE`, b.RecipientID).Scan(&ok)
	if err != nil {
		return admissionError(err)
	}
	state, err := lockInAppDelivery(ctx, tx, fact, id)
	if err != nil {
		return err
	}
	if state != "claimed" {
		return domain.ErrStaleFence
	}
	err = tx.QueryRow(ctx, `SELECT true FROM public.delivery_attempts a
 JOIN public.channel_deliveries d ON d.id=a.delivery_id
 WHERE d.id=$1 AND a.id=$2 AND a.owner_id=$3 AND d.owner_id=a.owner_id
 AND a.worker_fence=1 AND d.fence=a.worker_fence AND d.state='claimed'
 AND a.ordinal=1 AND a.predecessor_id IS NULL AND a.launch_intent_at IS NULL
 AND a.channel='in_app' AND a.decision='granted' AND a.decision_revision=$4
 AND a.authorization_id=$5 AND a.authorized_at=$6 AND a.not_after=$7
 AND EXISTS (SELECT FROM public.event_receipts WHERE source='astracode/contest-service' AND event_id=$8 AND occurred_at=$9)
 FOR UPDATE OF a`, id, f.AttemptID, f.OwnerID, d.Revision, d.Grant.ID, d.Grant.AuthorizedAt,
		d.Grant.NotAfter.UTC().Truncate(time.Microsecond), r.event, fact.Fact.OccurredAt.UTC().Truncate(time.Microsecond)).Scan(&ok)
	if err != nil {
		return admissionError(err)
	}
	return nil
}

const inAppUnresolved = `WITH eligible AS MATERIALIZED (
 SELECT d.id,d.recipient_id,d.contest_id,d.schedule_revision,d.starts_at,
 d.lease_until,a.id AS attempt_id,a.authorization_id,a.authorized_at,a.not_after,
 a.decision_revision,clock_timestamp() AS at
 FROM public.channel_deliveries d JOIN public.delivery_attempts a ON a.delivery_id=d.id
 WHERE d.id=$1 AND a.id=$2 AND d.state='claimed'
 AND NOT EXISTS(SELECT FROM public.inbox_items WHERE delivery_id=d.id)
 AND NOT EXISTS(SELECT FROM public.attempt_evidence WHERE attempt_id=a.id)
)`

const inAppStageSQL = inAppUnresolved + `, item AS (
 INSERT INTO public.inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,
 delivery_id,delivery_channel,contest_id,schedule_revision,starts_at,attempt_id,authorization_id)
 SELECT $3,recipient_id,'contest_starting_soon','contest_starting_soon/'||id::text,$4,at,
 id,'in_app',contest_id,schedule_revision,starts_at,attempt_id,authorization_id
 FROM eligible WHERE lease_until IS NOT NULL AND at>=authorized_at
 AND at<least(lease_until,starts_at,not_after,$5::timestamptz)
 RETURNING id,recipient_id,delivery_id
), bumped AS (
 UPDATE public.recipient_state s SET version=s.version+1 FROM item i
 WHERE s.recipient_id=i.recipient_id RETURNING i.delivery_id
), closed AS (
 UPDATE public.channel_deliveries d SET state='effect_committed'
 FROM bumped b WHERE d.id=b.delivery_id RETURNING d.id
)
INSERT INTO public.attempt_evidence(id,attempt_id,channel,decision_revision,
 authorization_id,outcome,recorded_at,inbox_id)
 SELECT $6,e.attempt_id,'in_app',e.decision_revision,e.authorization_id,
 'effect_committed',e.at,i.id FROM eligible e JOIN item i ON i.delivery_id=e.id
 JOIN closed c ON c.id=e.id RETURNING id`

func (r *InAppPrimaryReader) stageInApp(ctx context.Context, fact reminder.LogicalReminder, owner uuid.UUID) (*stagedInAppEffect, error) {
	deadline, ok := ctx.Deadline()
	if r == nil || r.begin == nil || !ok {
		return nil, domain.ErrUnapproved
	}
	if owner == uuid.Nil || owner != r.decision.Binding.Fence.OwnerID {
		return nil, domain.ErrStaleFence
	}
	cutoff := earlierDeadline(deadline, r.decision.Grant.NotAfter, r.decision.Grant.StartsAt)
	if ctx.Err() != nil || !time.Now().Before(cutoff) {
		return nil, domain.ErrDeadline
	}
	ctx, cancel := context.WithDeadline(ctx, earlierDeadline(cutoff, time.Now().Add(2*time.Second)))
	defer cancel()
	tx, err := r.begin(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	if err = r.lockEffect(ctx, tx, fact); err != nil {
		rollback(tx)
		return nil, err
	}
	f := r.decision.Binding.Fence
	item, itemErr := uuid.NewRandom()
	evidence, evidenceErr := uuid.NewRandom()
	if itemErr != nil || evidenceErr != nil {
		rollback(tx)
		return nil, domain.ErrUnavailable
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, inAppStageSQL, f.DeliveryID, f.AttemptID, item, fact.Fact.OccurredAt,
		cutoff.UTC().Truncate(time.Microsecond), evidence).Scan(&id)
	if err != nil || ctx.Err() != nil || id != evidence {
		rollback(tx)
		return nil, domain.ErrUnavailable
	}
	return &stagedInAppEffect{tx: tx, reader: r, fact: fact}, nil
}

// Acknowledged rollback is necessary but insufficient. The second transaction
// must also exclude a winning writer and close the matching fence atomically.
// Its COMMIT writes only abort evidence. Lost replies require primary recovery.
func (w *stagedInAppEffect) abortAndClose(ctx context.Context) error {
	if w == nil || w.tx == nil {
		return domain.ErrUnavailable
	}
	cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if w.tx.Rollback(cleanup) != nil {
		return domain.ErrUnavailable
	}
	ctx, stop := context.WithTimeout(ctx, 2*time.Second)
	defer stop()
	if ctx.Err() != nil {
		return domain.ErrUnavailable
	}
	tx, err := w.reader.begin(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return domain.ErrUnavailable
	}
	defer rollback(tx)
	if err = w.reader.lockEffect(ctx, tx, w.fact); err != nil {
		return err
	}
	f := w.reader.decision.Binding.Fence
	evidence, err := uuid.NewRandom()
	if err != nil {
		return domain.ErrUnavailable
	}
	var id uuid.UUID
	err = tx.QueryRow(ctx, inAppUnresolved+`, closed AS (
 UPDATE public.channel_deliveries d SET state='effect_not_committed'
 FROM eligible e WHERE d.id=e.id RETURNING d.id
 )
 INSERT INTO public.attempt_evidence(id,attempt_id,channel,decision_revision,
 authorization_id,outcome,recorded_at)
 SELECT $3,e.attempt_id,'in_app',e.decision_revision,e.authorization_id,'effect_not_committed',e.at
 FROM eligible e JOIN closed c ON c.id=e.id RETURNING id`, f.DeliveryID, f.AttemptID, evidence).Scan(&id)
	if err != nil {
		return admissionError(err)
	}
	if id != evidence || tx.Commit(ctx) != nil {
		return domain.ErrUnavailable
	}
	return nil
}
