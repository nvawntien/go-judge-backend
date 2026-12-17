package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/application/port/outbound"
	emailcase "go-judge-system/services/notification/internal/application/usecase/email"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// EmailDeliveryCandidate implements the existing Email compare-and-set store.
// Primary must be the owning writable primary, never a replica. Lease expiry never
// permits claim takeover; physical sender fencing and promotion remain separate gates.
type EmailDeliveryCandidate struct {
	Primary *pgxpool.Pool
	OwnerID uuid.UUID
	db      emailCandidateDB
	schema5 bool
}

// NewEmailDeliveryStore constructs the schema-5 store. The composition root
// must verify the owning database, role, and promoted migration before use.
func NewEmailDeliveryStore(primary *pgxpool.Pool, owner uuid.UUID) (*EmailDeliveryCandidate, error) {
	if primary == nil || owner == uuid.Nil {
		return nil, domain.ErrUnapproved
	}
	return &EmailDeliveryCandidate{Primary: primary, OwnerID: owner, schema5: true}, nil
}

type emailCandidateTx interface {
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
	Commit(context.Context) error
	Rollback(context.Context) error
}
type emailCandidateDB interface {
	begin(context.Context) (emailCandidateTx, error)
}
type emailPool struct{ p *pgxpool.Pool }

func (p emailPool) begin(ctx context.Context) (emailCandidateTx, error) {
	return p.p.BeginTx(ctx, pgx.TxOptions{})
}
func (s *EmailDeliveryCandidate) begin(ctx context.Context) (emailCandidateTx, error) {
	if s.db != nil {
		return s.db.begin(ctx)
	}
	if s.Primary == nil || s.OwnerID == uuid.Nil {
		return nil, domain.ErrUnapproved
	}
	return emailPool{s.Primary}.begin(ctx)
}
func emailRollback(tx emailCandidateTx) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = tx.Rollback(ctx)
}
func emailCommit(ctx context.Context, tx emailCandidateTx) error {
	if tx.Commit(ctx) != nil {
		return domain.ErrUnavailable
	}
	return nil
}
func emailExec(ctx context.Context, tx emailCandidateTx, sql string, args ...any) error {
	tag, err := tx.Exec(ctx, sql, args...)
	if err != nil {
		return domain.ErrUnavailable
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrStaleFence
	}
	return nil
}

// Claim serializes on the logical EMAIL delivery. It never touches in-app state,
// resumes a MAY_HAVE_STARTED attempt, or uses an expired lease as no-effect proof.
// retry_budget bounds all allocations, including the first, and is decremented atomically.
func (s *EmailDeliveryCandidate) Claim(ctx context.Context, id uuid.UUID, now time.Time) (entity.Fence, error) {
	if id == uuid.Nil || s.OwnerID == uuid.Nil || now.IsZero() {
		return entity.Fence{}, domain.ErrConflict
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return entity.Fence{}, domain.ErrUnavailable
	}
	defer emailRollback(tx)
	var state string
	var fence int64
	var budget int
	var eligible, expires, dbNow time.Time
	var recipient uuid.UUID
	err = tx.QueryRow(ctx, `SELECT state,fence,retry_budget,next_eligible_at,expires_at,recipient_id
 FROM channel_deliveries WHERE id=$1 AND channel='email' FOR UPDATE`, id).Scan(&state, &fence, &budget, &eligible, &expires, &recipient)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.Fence{}, domain.ErrNotFound
	}
	if err != nil {
		return entity.Fence{}, domain.ErrUnavailable
	}
	// Row-lock waits can consume eligibility. The separate statement below runs
	// only after FOR UPDATE has returned; a SELECT-list clock can run before it waits.
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&dbNow); err != nil {
		return entity.Fence{}, domain.ErrUnavailable
	}
	if state != "pending" || budget <= 0 || eligible.After(dbNow) || !dbNow.Before(expires) || now.After(dbNow) {
		return entity.Fence{}, domain.ErrConflict
	}
	if s.schema5 {
		var remainder *int16
		if err := tx.QueryRow(ctx, `SELECT starts_at_submicro_ns FROM channel_deliveries WHERE id=$1`, id).Scan(&remainder); err != nil {
			return entity.Fence{}, domain.ErrUnavailable
		}
		if remainder == nil {
			return entity.Fence{}, domain.ErrConflict
		}
	}
	var ordinal int
	var predecessor *uuid.UUID
	err = tx.QueryRow(ctx, `SELECT COALESCE(MAX(ordinal),0)+1 FROM delivery_attempts WHERE delivery_id=$1`, id).Scan(&ordinal)
	if err != nil {
		return entity.Fence{}, domain.ErrUnavailable
	}
	if ordinal > 1 {
		var prior uuid.UUID
		var raw []byte
		err = tx.QueryRow(ctx, `SELECT a.id,c.outcome FROM delivery_attempts a JOIN notification_email_candidate_state c ON c.attempt_id=a.id
 WHERE a.delivery_id=$1 ORDER BY a.ordinal DESC LIMIT 1`, id).Scan(&prior, &raw)
		var evidence entity.OutcomeEvidence
		if err != nil || json.Unmarshal(raw, &evidence) != nil || evidence.Outcome != entity.TransientNotAccepted {
			return entity.Fence{}, domain.ErrConflict
		}
		predecessor = &prior
	}
	if fence == int64(^uint64(0)>>1) {
		return entity.Fence{}, domain.ErrConflict
	}
	result := entity.Fence{DeliveryID: id, AttemptID: uuid.New(), OwnerID: s.OwnerID, Generation: fence + 1}
	if err = emailExec(ctx, tx, `INSERT INTO delivery_attempts(id,delivery_id,recipient_id,channel,ordinal,worker_fence,owner_id,predecessor_id,starts_at)
 SELECT $1,id,recipient_id,channel,$2,$3,$4,$5,starts_at FROM channel_deliveries WHERE id=$6 AND channel='email'`, result.AttemptID, ordinal, result.Generation, result.OwnerID, predecessor, id); err != nil {
		return entity.Fence{}, err
	}
	if err = emailExec(ctx, tx, `INSERT INTO notification_email_candidate_state(attempt_id) VALUES($1)`, result.AttemptID); err != nil {
		return entity.Fence{}, err
	}
	if err = emailExec(ctx, tx, `UPDATE channel_deliveries SET state='claimed',fence=$2,owner_id=$3,lease_until=LEAST(clock_timestamp()+interval '30 seconds',expires_at),retry_budget=retry_budget-1 WHERE id=$1`, id, result.Generation, result.OwnerID); err != nil {
		return entity.Fence{}, err
	}
	if err = emailCommit(ctx, tx); err != nil {
		return result, err
	}
	return result, nil
}

type emailLocked struct {
	state                        string
	lease, starts, now           time.Time
	contest, reminder, recipient uuid.UUID
	revision                     int64
	predecessor                  *uuid.UUID
	decisionRaw, outcomeRaw      []byte
	launch                       *time.Time
	decision                     entity.ReminderDecision
	outcome                      *entity.OutcomeEvidence
}

func (s *EmailDeliveryCandidate) emailLock(ctx context.Context, tx emailCandidateTx, f entity.Fence) (emailLocked, error) {
	var row emailLocked
	if f.DeliveryID == uuid.Nil || f.AttemptID == uuid.Nil || f.OwnerID == uuid.Nil || f.Generation <= 0 {
		return row, domain.ErrStaleFence
	}
	err := tx.QueryRow(ctx, `SELECT d.state,d.lease_until,d.starts_at,d.contest_id,d.schedule_revision,d.reminder_id,d.recipient_id,
 a.predecessor_id,c.decision,c.outcome,a.launch_intent_at
 FROM channel_deliveries d JOIN delivery_attempts a ON a.delivery_id=d.id
 JOIN notification_email_candidate_state c ON c.attempt_id=a.id
 WHERE d.id=$1 AND a.id=$2 AND d.owner_id=$3 AND a.owner_id=$3 AND d.fence=$4 AND a.worker_fence=$4 AND d.channel='email'
 FOR UPDATE OF d,a,c`, f.DeliveryID, f.AttemptID, f.OwnerID, f.Generation).Scan(&row.state, &row.lease, &row.starts, &row.contest, &row.revision, &row.reminder, &row.recipient, &row.predecessor, &row.decisionRaw, &row.outcomeRaw, &row.launch)
	if errors.Is(err, pgx.ErrNoRows) {
		return row, domain.ErrStaleFence
	}
	if err != nil {
		return row, domain.ErrUnavailable
	}
	if s.schema5 {
		var remainder *int16
		if err := tx.QueryRow(ctx, `SELECT starts_at_submicro_ns FROM channel_deliveries WHERE id=$1`, f.DeliveryID).Scan(&remainder); err != nil {
			return row, domain.ErrUnavailable
		}
		if remainder == nil || *remainder < 0 || *remainder > 999 {
			return row, domain.ErrConflict
		}
		row.starts = row.starts.Add(time.Duration(*remainder) * time.Nanosecond)
	}
	// Fetch database time in a new statement after ALL owning row locks return.
	// Outcome/recovery reads use the same serialized row without treating expiry as
	// permission to erase accepted evidence or manufacture absence.
	if err = tx.QueryRow(ctx, `SELECT clock_timestamp()`).Scan(&row.now); err != nil {
		return row, domain.ErrUnavailable
	}
	if len(row.decisionRaw) > 0 {
		if json.Unmarshal(row.decisionRaw, &row.decision) != nil || emailcase.ValidateDecision(row.decision) != nil || !row.matches(row.decision.Binding, f) {
			return row, domain.ErrConflict
		}
	}
	if len(row.outcomeRaw) > 0 {
		var evidence entity.OutcomeEvidence
		if json.Unmarshal(row.outcomeRaw, &evidence) != nil || emailcase.ValidateEvidence(row.decision, evidence) != nil {
			return row, domain.ErrConflict
		}
		row.outcome = &evidence
	}
	return row, nil
}
func (r emailLocked) matches(b entity.ReminderBinding, f entity.Fence) bool {
	predecessor := uuid.Nil
	if r.predecessor != nil {
		predecessor = *r.predecessor
	}
	return b.Fence == f && b.ContestID == r.contest && b.ScheduleRevision == r.revision && b.ReminderID == r.reminder && b.RecipientID == r.recipient && b.PredecessorID == predecessor && b.StartsAt.Equal(r.starts) && b.Channel == entity.Email && b.Kind == entity.ThirtyMinute
}
func (s *EmailDeliveryCandidate) mutate(ctx context.Context, f entity.Fence, fn func(emailCandidateTx, emailLocked) error) error {
	tx, err := s.begin(ctx)
	if err != nil {
		return domain.ErrUnavailable
	}
	defer emailRollback(tx)
	row, err := s.emailLock(ctx, tx, f)
	if err != nil {
		return err
	}
	if err = fn(tx, row); err != nil {
		return err
	}
	return emailCommit(ctx, tx)
}
func (s *EmailDeliveryCandidate) RenewCAS(ctx context.Context, f entity.Fence, until time.Time) error {
	return s.mutate(ctx, f, func(tx emailCandidateTx, r emailLocked) error {
		if r.state != "claimed" || !r.now.Before(r.lease) || !r.now.Before(until) || until.After(r.starts) || until.After(r.now.Add(30*time.Second)) {
			return domain.ErrDeadline
		}
		if r.decision.Grant != nil && (!r.now.Before(r.decision.Grant.NotAfter) || until.After(r.decision.Grant.NotAfter)) {
			return domain.ErrDeadline
		}
		return emailExec(ctx, tx, `UPDATE channel_deliveries SET lease_until=$2 WHERE id=$1`, f.DeliveryID, until)
	})
}
func (s *EmailDeliveryCandidate) StoreDecisionCAS(ctx context.Context, f entity.Fence, d entity.ReminderDecision) error {
	if emailcase.ValidateDecision(d) != nil || d.Binding.Fence != f {
		return domain.ErrConflict
	}
	return s.mutate(ctx, f, func(tx emailCandidateTx, r emailLocked) error {
		if !r.matches(d.Binding, f) {
			return domain.ErrConflict
		}
		if len(r.decisionRaw) > 0 {
			if emailcase.EqualDecision(r.decision, d) {
				return nil
			}
			// Only a newer assessment of the same previously deferred binding may advance.
			if r.decision.Decision != entity.DecisionDeferred || d.Revision <= r.decision.Revision || !emailcase.EqualBinding(r.decision.Binding, d.Binding) || r.launch != nil || r.outcome != nil {
				return domain.ErrConflict
			}
		}
		if r.state != "claimed" || !r.now.Before(r.lease) {
			return domain.ErrStaleFence
		}
		if !r.now.Before(r.starts) || (d.Grant != nil && !r.now.Before(d.Grant.NotAfter)) {
			return domain.ErrDeadline
		}
		var authID *uuid.UUID
		var authorized, notAfter *time.Time
		if d.Grant != nil {
			authID = &d.Grant.ID
			authorized = &d.Grant.AuthorizedAt
			notAfter = &d.Grant.NotAfter
		}
		if err := emailExec(ctx, tx, `UPDATE delivery_attempts SET decision=$2,decision_revision=$3,authorization_id=$4,authorized_at=$5,not_after=$6 WHERE id=$1`, f.AttemptID, d.Decision, d.Revision, authID, authorized, notAfter); err != nil {
			return err
		}
		raw, err := json.Marshal(d)
		if err != nil {
			return domain.ErrConflict
		}
		return emailExec(ctx, tx, `UPDATE notification_email_candidate_state SET decision=$2::jsonb WHERE attempt_id=$1`, f.AttemptID, string(raw))
	})
}
func (s *EmailDeliveryCandidate) BeginLaunchCAS(ctx context.Context, f entity.Fence, observed time.Time) error {
	return s.mutate(ctx, f, func(tx emailCandidateTx, r emailLocked) error {
		// Deliberately not idempotent: a repeated successful return would grant another send.
		if r.state != "claimed" || r.launch != nil || r.outcome != nil {
			return domain.ErrConflict
		}
		if emailcase.ValidateGranted(r.decision) != nil {
			return domain.ErrConflict
		}
		g := r.decision.Grant
		if observed.Before(g.AuthorizedAt) || !observed.Before(g.NotAfter) || r.now.Before(g.AuthorizedAt) || !r.now.Before(g.NotAfter) || !r.now.Before(r.lease) {
			return domain.ErrDeadline
		}
		return emailExec(ctx, tx, `UPDATE delivery_attempts SET launch_intent_at=clock_timestamp() WHERE id=$1 AND launch_intent_at IS NULL`, f.AttemptID)
	})
}
func (s *EmailDeliveryCandidate) RecordOutcomeCAS(ctx context.Context, f entity.Fence, e entity.OutcomeEvidence) error {
	return s.mutate(ctx, f, func(tx emailCandidateTx, r emailLocked) error {
		return recordEmailOutcome(ctx, tx, f, r, e)
	})
}

// recordEmailOutcome uses the already locked delivery, attempt and evidence rows.
func recordEmailOutcome(ctx context.Context, tx emailCandidateTx, f entity.Fence, r emailLocked, e entity.OutcomeEvidence) error {
	if emailcase.ValidateEvidence(r.decision, e) != nil {
		return domain.ErrConflict
	}
	if r.outcome != nil {
		prior, _ := json.Marshal(r.outcome)
		next, _ := json.Marshal(e)
		if string(prior) != string(next) {
			return domain.ErrConflict
		}
		return nil
	}
	if r.launch == nil && e.Outcome != entity.NotStarted {
		return domain.ErrConflict
	}
	if r.launch != nil && e.Outcome == entity.NotStarted {
		return domain.ErrConflict
	}
	if err := emailExec(ctx, tx, `INSERT INTO attempt_evidence(id,attempt_id,channel,decision_revision,authorization_id,outcome,recorded_at)
 VALUES($1,$2,'email',$3,$4,$5,$6)`, e.ID, f.AttemptID, r.decision.Revision, e.GrantID, e.Outcome, e.RecordedAt); err != nil {
		return err
	}
	raw, err := json.Marshal(e)
	if err != nil {
		return domain.ErrConflict
	}
	if err = emailExec(ctx, tx, `UPDATE notification_email_candidate_state SET outcome=$2::jsonb WHERE attempt_id=$1`, f.AttemptID, string(raw)); err != nil {
		return err
	}
	state := string(e.Outcome)
	if e.Outcome == entity.NotStarted {
		// schema2 has no NOT_STARTED channel projection. Keep the exact legal
		// outcome, hold the delivery and grant no automatic retry capability.
		state = "recovering"
	}
	return emailExec(ctx, tx, `UPDATE channel_deliveries SET state=$2 WHERE id=$1`, f.DeliveryID, state)
}
func (s *EmailDeliveryCandidate) RecoverPrimary(ctx context.Context, f entity.Fence) (entity.AttemptState, error) {
	tx, err := s.begin(ctx)
	if err != nil {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	defer emailRollback(tx)
	row, err := s.emailLock(ctx, tx, f)
	if err != nil {
		return entity.AttemptState{}, err
	}
	if len(row.decisionRaw) == 0 {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	result := entity.AttemptState{Decision: row.decision, Outcome: row.outcome}
	if err = emailCommit(ctx, tx); err != nil {
		return entity.AttemptState{}, err
	}
	return result, nil
}

// ReadClaimedAttempt validates the complete binding under the original fence
// and permits a genuinely committed claim with no Contest decision yet.
func (s *EmailDeliveryCandidate) ReadClaimedAttempt(ctx context.Context, binding entity.ReminderBinding) (entity.AttemptState, error) {
	if s == nil || !s.schema5 {
		return entity.AttemptState{}, domain.ErrUnapproved
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	defer emailRollback(tx)
	row, err := s.emailLock(ctx, tx, binding.Fence)
	if err != nil {
		return entity.AttemptState{}, err
	}
	if !row.matches(binding, binding.Fence) {
		return entity.AttemptState{}, domain.ErrConflict
	}
	if err := emailCommit(ctx, tx); err != nil {
		return entity.AttemptState{}, err
	}
	return entity.AttemptState{Decision: row.decision, Outcome: row.outcome}, nil
}

// AcknowledgedEmailOutcome lets a restarted worker resume retry scheduling
// after a committed acknowledgement without another authority call.
func (s *EmailDeliveryCandidate) AcknowledgedEmailOutcome(ctx context.Context, binding entity.ReminderBinding) (entity.AttemptState, bool, error) {
	var state entity.AttemptState
	var found bool
	err := s.mutate(ctx, binding.Fence, func(tx emailCandidateTx, row emailLocked) error {
		if !row.matches(binding, binding.Fence) {
			return domain.ErrConflict
		}
		if row.outcome == nil {
			return nil
		}
		outcome := *row.outcome
		var revision *int64
		var committed *time.Time
		var pending bool
		if err := tx.QueryRow(ctx, `SELECT report_pending,outcome_revision,contest_committed_at
 FROM attempt_evidence WHERE id=$1`, outcome.ID).Scan(&pending, &revision, &committed); err != nil {
			return domain.ErrUnavailable
		}
		if pending {
			return nil
		}
		if revision == nil || *revision <= 0 || committed == nil || committed.IsZero() {
			return domain.ErrConflict
		}
		outcome.OutcomeRevision, outcome.ContestCommittedAt = *revision, *committed
		state = entity.AttemptState{Decision: row.decision, Outcome: &outcome}
		found = true
		return nil
	})
	if err != nil {
		return entity.AttemptState{}, false, err
	}
	return state, found, nil
}

// AcknowledgeEmailReport records the authority's independent outcome revision
// on the exact local evidence. Replaying the same acknowledgement is harmless.
func (s *EmailDeliveryCandidate) AcknowledgeEmailReport(ctx context.Context, remote entity.OutcomeEvidence) error {
	if s == nil || !s.schema5 || remote.OutcomeRevision <= 0 || remote.ContestCommittedAt.IsZero() {
		return domain.ErrConflict
	}
	return s.mutate(ctx, remote.Binding.Fence, func(tx emailCandidateTx, row emailLocked) error {
		local := remote
		local.OutcomeRevision, local.ContestCommittedAt = 0, time.Time{}
		if row.outcome == nil || !row.matches(remote.Binding, remote.Binding.Fence) ||
			local.ID != row.outcome.ID || local.GrantID != row.outcome.GrantID ||
			local.Outcome != row.outcome.Outcome || !local.RecordedAt.Equal(row.outcome.RecordedAt) {
			return domain.ErrConflict
		}
		return emailExec(ctx, tx, `UPDATE attempt_evidence
 SET outcome_revision=$2,contest_committed_at=$3,report_pending=false,report_next_at=NULL
 WHERE id=$1 AND ((report_pending AND outcome_revision IS NULL)
 OR (NOT report_pending AND outcome_revision=$2 AND contest_committed_at=$3))`,
			remote.ID, remote.OutcomeRevision, remote.ContestCommittedAt)
	})
}

func (s *EmailDeliveryCandidate) ScheduleKnownSafeRetry(ctx context.Context, f entity.Fence, next time.Time) error {
	return s.mutate(ctx, f, func(tx emailCandidateTx, r emailLocked) error {
		if r.outcome == nil || r.outcome.Outcome != entity.TransientNotAccepted || r.state != "transient_not_accepted" {
			return domain.ErrConflict
		}
		if !r.now.Before(next) || !next.Before(r.starts) {
			return domain.ErrDeadline
		}
		if s.schema5 {
			var acknowledged bool
			if err := tx.QueryRow(ctx, `SELECT NOT report_pending AND outcome_revision IS NOT NULL
 FROM attempt_evidence WHERE id=$1`, r.outcome.ID).Scan(&acknowledged); err != nil {
				return domain.ErrUnavailable
			}
			if !acknowledged {
				return domain.ErrConflict
			}
		}
		// This changes eligibility only. New Claim consumes budget, allocates a new fence
		// and cites the exact predecessor; its existing grant can never be transferred.
		return emailExec(ctx, tx, `UPDATE channel_deliveries SET state='pending',next_eligible_at=$2
 WHERE id=$1 AND retry_budget>0`, f.DeliveryID, next)
	})
}

var _ outbound.DeliveryStore = (*EmailDeliveryCandidate)(nil)
