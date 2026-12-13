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

// InAppPrimaryReader only observes an existing grant on the verified schema-5
// primary. It cannot claim, launch, issue a grant or write an outcome.
type InAppPrimaryReader struct {
	begin    func(context.Context, pgx.TxOptions) (pgx.Tx, error)
	decision entity.ReminderDecision
	event    uuid.UUID
	digest   [32]byte
}

var _ reminder.InAppPrimary = (*InAppPrimaryReader)(nil)

// NewInAppPrimaryReader binds the caller's original validated grant. The SQL
// projection alone cannot reproduce all native decision fields. Rebuild the
// logical key at occurrence time solely to check the immutable delivery ID.
func NewInAppPrimaryReader(pool *pgxpool.Pool, fact reminder.LogicalReminder, decision entity.ReminderDecision) (*InAppPrimaryReader, error) {
	if pool == nil {
		return nil, domain.ErrUnavailable
	}
	b := decision.Binding
	if b.Channel != entity.InApp || decision.Decision != entity.DecisionGranted || reminder.ValidateAuthorityState(b, entity.AttemptState{Decision: decision}) != nil ||
		b.ContestID != fact.ContestID || b.ScheduleRevision != fact.ScheduleRevision || b.RecipientID != fact.RecipientID || b.ReminderID != fact.ReminderID || !b.StartsAt.Equal(fact.StartsAt) {
		return nil, domain.ErrConflict
	}
	// Contest samples one PostgreSQL clock for both fields. There is no
	// submicrosecond storage for authorized_at on this schema, so never round
	// a different grant into a match. Only starts_at carries a remainder.
	if !decision.ObservedAt.Equal(decision.Grant.AuthorizedAt) || decision.Grant.AuthorizedAt.Nanosecond()%1000 != 0 {
		return nil, domain.ErrConflict
	}
	plan, err := reminder.PlanLogicalReminder(fact, fact.Fact.OccurredAt)
	if err != nil {
		return nil, domain.ErrConflict
	}
	for _, e := range plan.Effects {
		if e.Channel == string(entity.InApp) && e.TargetID == b.Fence.DeliveryID {
			grant := *decision.Grant
			decision.Grant = &grant
			return &InAppPrimaryReader{begin: pool.BeginTx, decision: decision, event: fact.Fact.ID, digest: fact.Fact.Digest}, nil
		}
	}
	return nil, domain.ErrConflict
}

// RecoverPrimary serializes with the effect writer on the owning rows. A
// second READ COMMITTED statement sees commits that finished during lock wait.
// Only an existing linked winner is conclusive. Absence does not certify abort.
func (r *InAppPrimaryReader) RecoverPrimary(ctx context.Context, f entity.Fence) (entity.AttemptState, error) {
	if r == nil || r.begin == nil {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	b := r.decision.Binding
	if f != b.Fence {
		return entity.AttemptState{}, domain.ErrStaleFence
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	tx, err := r.begin(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	defer rollback(tx)
	grant := *r.decision.Grant
	var predecessor *uuid.UUID
	if b.PredecessorID != uuid.Nil {
		predecessor = &b.PredecessorID
	}
	var state string
	err = tx.QueryRow(ctx, `SELECT d.state FROM public.channel_deliveries d
 JOIN public.delivery_attempts a ON a.delivery_id=d.id AND a.channel=d.channel
 WHERE current_database()='notification_db' AND NOT pg_is_in_recovery() AND current_setting('transaction_read_only')='off'
 AND a.recipient_id=d.recipient_id AND a.starts_at=d.starts_at AND a.launch_intent_at IS NULL
 AND d.channel='in_app' AND d.id=$1 AND a.id=$2 AND a.owner_id=$3 AND d.owner_id=a.owner_id
 AND a.worker_fence=$4 AND d.fence=a.worker_fence AND d.recipient_id=$5
 AND d.contest_id=$6 AND d.schedule_revision=$7 AND d.reminder_id=$8
 AND d.reminder_kind='starting_soon_30m' AND d.starts_at=$9 AND d.starts_at_submicro_ns=$10
 AND a.predecessor_id IS NOT DISTINCT FROM $11::uuid AND a.decision='granted'
 AND a.decision_revision=$12 AND a.authorization_id=$13 AND a.authorized_at=$14 AND a.not_after=$15
 FOR UPDATE OF d,a`, f.DeliveryID, f.AttemptID, f.OwnerID, f.Generation, b.RecipientID, b.ContestID, b.ScheduleRevision, b.ReminderID,
		b.StartsAt.UTC().Truncate(time.Microsecond), int16(b.StartsAt.Nanosecond()%1000), predecessor, r.decision.Revision, grant.ID,
		grant.AuthorizedAt.UTC(), grant.NotAfter.UTC().Truncate(time.Microsecond)).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.AttemptState{}, domain.ErrStaleFence
	}
	if err != nil {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	var outcomeID *uuid.UUID
	var recorded, committed *time.Time
	var revision *int64
	var winner, hasInbox bool
	err = tx.QueryRow(ctx, `SELECT e.id,e.recorded_at,e.contest_committed_at,e.outcome_revision,
 i.id IS NOT NULL, COALESCE(e.outcome=$6 AND e.decision_revision=$7 AND e.authorization_id=$8
 AND ((e.outcome='effect_committed' AND e.inbox_id=i.id
 AND i.attempt_id=e.attempt_id AND i.authorization_id=e.authorization_id AND i.kind='contest_starting_soon')
 OR (e.outcome='effect_not_committed' AND e.inbox_id IS NULL AND i.id IS NULL))
 AND e.report_pending=(e.outcome_revision IS NULL),false)
 FROM public.reminder_fact_aliases a
 JOIN public.event_receipts r USING(source,event_id)
 JOIN public.effect_receipts x ON x.source=a.source AND x.event_id=a.event_id AND x.target_id=a.delivery_id
 AND x.recipient_id=a.recipient_id AND x.effect_kind=a.channel
 LEFT JOIN public.attempt_evidence e ON e.attempt_id=$2 AND e.channel=a.channel
 LEFT JOIN public.inbox_items i ON i.delivery_id=a.delivery_id
 WHERE a.delivery_id=$1 AND a.channel='in_app' AND a.source='astracode/contest-service'
 AND a.event_id=$3 AND r.known_digest=$4 AND r.event_type='astracode.contest.starting-soon.v1'
 AND r.subject=$5`, f.DeliveryID, f.AttemptID, r.event, r.digest[:], b.ContestID.String(), state, r.decision.Revision, grant.ID).Scan(&outcomeID, &recorded, &committed, &revision, &hasInbox, &winner)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.AttemptState{}, domain.ErrConflict
	}
	if err != nil {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	result := entity.AttemptState{Decision: r.decision}
	result.Decision.Grant = &grant
	committedEffect := state == "effect_committed"
	if hasInbox || outcomeID != nil || committedEffect || state == "effect_not_committed" {
		if !winner || hasInbox != committedEffect || (!committedEffect && state != "effect_not_committed") || outcomeID == nil || *outcomeID == uuid.Nil || recorded == nil || recorded.IsZero() || (revision == nil) != (committed == nil) {
			return entity.AttemptState{}, domain.ErrConflict
		}
		result.Outcome = &entity.OutcomeEvidence{ID: *outcomeID, Binding: b, GrantID: grant.ID, Outcome: entity.Outcome(state), RecordedAt: recorded.UTC()}
		if revision != nil {
			result.Outcome.OutcomeRevision = *revision
			result.Outcome.ContestCommittedAt = committed.UTC()
			if reminder.ValidateAuthorityState(b, result) != nil {
				return entity.AttemptState{}, domain.ErrConflict
			}
		}
	}
	if tx.Commit(ctx) != nil || ctx.Err() != nil {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	return result, nil
}
