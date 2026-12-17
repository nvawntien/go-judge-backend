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

// CheckInAppBinding precedes explicit OBSERVE or SEAL. Unlike admission it
// cannot claim a pending delivery, even if the caller lost its local fence.
func (s InAppAdmission) CheckInAppBinding(ctx context.Context, fact reminder.LogicalReminder, b entity.ReminderBinding) error {
	id, err := reminder.InAppDeliveryID(fact)
	if err != nil || id != b.Fence.DeliveryID || b.ReminderID != fact.ReminderID || b.ContestID != fact.ContestID ||
		b.ScheduleRevision != fact.ScheduleRevision || b.RecipientID != fact.RecipientID || !b.StartsAt.Equal(fact.StartsAt) {
		return domain.ErrConflict
	}
	return s.withAttempt(ctx, b, func(tx pgx.Tx) error {
		_, err := lockInAppDelivery(ctx, tx, fact, id)
		return err
	})
}

// StoreDecisionCAS records only the schema-five projection. Contest owns
// the original immutable native reply. No lease, launch or outcome changes.
func (s InAppAdmission) StoreDecisionCAS(ctx context.Context, f entity.Fence, d entity.ReminderDecision) error {
	_, err := s.AdvanceDecision(ctx, f, d)
	return err
}

// AdvanceDecision distinguishes a newly committed transition from a replay.
// An ambiguous commit cannot confer permission to start a physical effect.
func (s InAppAdmission) AdvanceDecision(ctx context.Context, f entity.Fence, d entity.ReminderDecision) (bool, error) {
	if d.Binding.Fence != f || reminder.ValidateAuthorityState(d.Binding, entity.AttemptState{Decision: d}) != nil {
		return false, domain.ErrConflict
	}
	if g := d.Grant; g != nil && (!g.AuthorizedAt.Equal(d.ObservedAt) || g.AuthorizedAt.Nanosecond()%1000 != 0) {
		return false, domain.ErrConflict
	}
	advanced := false
	err := s.withAttempt(ctx, d.Binding, func(tx pgx.Tx) error {
		var prior decisionProjection
		err := tx.QueryRow(ctx, `SELECT decision,decision_revision,authorization_id,authorized_at,not_after
 FROM public.delivery_attempts WHERE id=$1`, f.AttemptID).Scan(&prior.class, &prior.revision, &prior.grant, &prior.at, &prior.until)
		if err != nil {
			return admissionError(err)
		}
		write, err := prior.advance(d)
		if err != nil || !write {
			return err
		}
		var grant, at, until any
		if g := d.Grant; g != nil {
			grant, at, until = g.ID, g.AuthorizedAt, g.NotAfter.UTC().Truncate(time.Microsecond)
		}
		tag, err := tx.Exec(ctx, `UPDATE public.delivery_attempts
 SET decision=$2,decision_revision=$3,authorization_id=$4,authorized_at=$5,not_after=$6
 WHERE id=$1 AND decision_revision IS NOT DISTINCT FROM $7::bigint
 AND (decision IS NULL OR decision='deferred_no_grant') AND launch_intent_at IS NULL`,
			f.AttemptID, string(d.Decision), d.Revision, grant, at, until, prior.revision)
		if err != nil {
			return domain.ErrUnavailable
		}
		if tag.RowsAffected() != 1 {
			return domain.ErrStaleFence
		}
		advanced = true
		return nil
	})
	return advanced && err == nil, err
}

type decisionProjection struct {
	class     *string
	revision  *int64
	grant     *uuid.UUID
	at, until *time.Time
}

func (p decisionProjection) advance(d entity.ReminderDecision) (bool, error) {
	if p.class == nil {
		return d.Decision != entity.DecisionUnknown, nil
	}
	if d.Decision == entity.DecisionUnknown {
		return false, domain.ErrUnavailable
	}
	if p.revision == nil || *p.revision > d.Revision {
		return false, domain.ErrConflict
	}
	if *p.revision < d.Revision {
		if *p.class != string(entity.DecisionDeferred) {
			return false, domain.ErrConflict
		}
		return true, nil
	}
	if *p.class != string(d.Decision) {
		return false, domain.ErrConflict
	}
	if g := d.Grant; g != nil && (p.grant == nil || *p.grant != g.ID || p.at == nil || !p.at.Equal(g.AuthorizedAt) ||
		p.until == nil || !p.until.Equal(g.NotAfter.Truncate(time.Microsecond))) {
		return false, domain.ErrConflict
	}
	return false, nil
}

func (s InAppAdmission) withAttempt(ctx context.Context, b entity.ReminderBinding, fn func(pgx.Tx) error) error {
	f := b.Fence
	if s.Pool == nil {
		return domain.ErrUnavailable
	}
	if reminder.ValidateBinding(b) != nil || b.Channel != entity.InApp || f.Generation != 1 || b.PredecessorID != uuid.Nil {
		return domain.ErrConflict
	}
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return domain.ErrUnavailable
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	// Match admission's lock order. Do not hold either row across a remote call.
	var ok bool
	err = tx.QueryRow(ctx, `SELECT true FROM public.channel_deliveries
 WHERE current_database()='notification_db' AND NOT pg_is_in_recovery()
 AND current_setting('transaction_read_only')='off'
 AND id=$1 AND recipient_id=$2 AND contest_id=$3 AND schedule_revision=$4
 AND reminder_id=$5 AND channel='in_app' AND reminder_kind='starting_soon_30m'
 AND starts_at=$6 AND starts_at_submicro_ns=$7 AND owner_id=$8 AND fence=1
 AND state IN ('claimed','recovering') FOR UPDATE`, f.DeliveryID, b.RecipientID, b.ContestID, b.ScheduleRevision,
		b.ReminderID, b.StartsAt.UTC().Truncate(time.Microsecond), int16(b.StartsAt.Nanosecond()%1000), f.OwnerID).Scan(&ok)
	if err != nil {
		return admissionError(err)
	}
	err = tx.QueryRow(ctx, `SELECT true FROM public.delivery_attempts a
 WHERE a.id=$1 AND a.delivery_id=$2 AND a.owner_id=$3 AND a.worker_fence=1
 AND a.channel='in_app' AND a.recipient_id=$4 AND a.starts_at=$5
 AND a.ordinal=1 AND a.predecessor_id IS NULL AND a.launch_intent_at IS NULL
 AND NOT EXISTS(SELECT 1 FROM public.attempt_evidence WHERE attempt_id=a.id)
 FOR UPDATE`, f.AttemptID, f.DeliveryID, f.OwnerID, b.RecipientID, b.StartsAt.UTC().Truncate(time.Microsecond)).Scan(&ok)
	if err != nil {
		return admissionError(err)
	}
	if err = fn(tx); err != nil {
		return err
	}
	if tx.Commit(ctx) != nil {
		return domain.ErrUnavailable
	}
	return nil
}
