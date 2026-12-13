package postgres

import (
	"context"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// DueEmailIDs supplies bounded hints. Claim still owns the authoritative
// row lock, clock, retry budget and fence allocation.
func (s *EmailDeliveryCandidate) DueEmailIDs(ctx context.Context, limit int) ([]uuid.UUID, error) {
	if s == nil || !s.schema5 || limit < 1 || limit > 100 {
		return nil, domain.ErrUnapproved
	}
	rows, err := s.Primary.Query(ctx, `SELECT id FROM channel_deliveries
 WHERE channel='email' AND state='pending' AND starts_at_submicro_ns IS NOT NULL
 AND next_eligible_at <= statement_timestamp() AND expires_at > statement_timestamp()
 AND retry_budget > 0 ORDER BY next_eligible_at,id LIMIT $1`, limit)
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	defer rows.Close()
	ids := make([]uuid.UUID, 0, limit)
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil || id == uuid.Nil {
			return nil, domain.ErrUnavailable
		}
		ids = append(ids, id)
	}
	if rows.Err() != nil {
		return nil, domain.ErrUnavailable
	}
	return ids, nil
}

// ClaimedEmailBinding reconstructs the exact binding from the owning primary
// under the same fence. Before dispatch, an abandoned launch is terminalized
// for outcome reporting only. A still-live launch must not reenter processing.
func (s *EmailDeliveryCandidate) ClaimedEmailBinding(ctx context.Context, fence entity.Fence) (entity.ReminderBinding, error) {
	if s == nil || !s.schema5 {
		return entity.ReminderBinding{}, domain.ErrUnapproved
	}
	tx, err := s.begin(ctx)
	if err != nil {
		return entity.ReminderBinding{}, domain.ErrUnavailable
	}
	defer emailRollback(tx)
	row, err := s.emailLock(ctx, tx, fence)
	if err != nil {
		return entity.ReminderBinding{}, err
	}
	binding := entity.ReminderBinding{
		Fence: fence, ReminderID: row.reminder, ContestID: row.contest,
		RecipientID: row.recipient, ScheduleRevision: row.revision,
		Channel: entity.Email, Kind: entity.ThirtyMinute, StartsAt: row.starts.UTC(),
	}
	if row.predecessor != nil {
		binding.PredecessorID = *row.predecessor
	}
	if row.launch != nil && row.outcome == nil {
		// The selector is only a hint. Recheck the exact native grant after
		// taking all locks, since SQL timestamps truncate submicroseconds.
		// Expiry proves neither physical closure nor non-acceptance.
		grant := row.decision.Grant
		if row.state != "claimed" || grant == nil || row.lease.IsZero() ||
			row.now.Before(row.lease) || row.now.Before(grant.NotAfter) {
			return entity.ReminderBinding{}, domain.ErrConflict
		}
		evidence := entity.OutcomeEvidence{
			ID: uuid.New(), Binding: binding, GrantID: grant.ID,
			Outcome: entity.Indeterminate, RecordedAt: row.now.UTC(),
		}
		if err := recordEmailOutcome(ctx, tx, fence, row, evidence); err != nil {
			return entity.ReminderBinding{}, err
		}
	}
	if err := emailCommit(ctx, tx); err != nil {
		return entity.ReminderBinding{}, err
	}
	return binding, nil
}

// RecoverableEmailFences locates original attempts after a worker restart.
// Expired launches without evidence are selected only for indeterminate
// recovery. No launched attempt is eligible for a replacement send.
func (s *EmailDeliveryCandidate) RecoverableEmailFences(ctx context.Context, limit int) ([]entity.Fence, error) {
	if s == nil || !s.schema5 || limit < 1 || limit > 100 {
		return nil, domain.ErrUnapproved
	}
	rows, err := s.Primary.Query(ctx, `SELECT d.id,a.id,a.owner_id,a.worker_fence
 FROM channel_deliveries d JOIN delivery_attempts a ON a.delivery_id=d.id
 AND a.owner_id=d.owner_id AND a.worker_fence=d.fence
 JOIN notification_email_candidate_state c ON c.attempt_id=a.id
 LEFT JOIN attempt_evidence e ON e.attempt_id=a.id
 WHERE d.channel='email' AND d.starts_at_submicro_ns IS NOT NULL AND (
 (e.report_pending AND (e.report_next_at IS NULL OR e.report_next_at <= statement_timestamp()))
 OR (d.state='claimed' AND a.launch_intent_at IS NOT NULL AND e.attempt_id IS NULL
 AND c.outcome IS NULL AND d.lease_until<=statement_timestamp() AND a.not_after<=statement_timestamp())
 OR (NOT e.report_pending AND e.outcome_revision IS NOT NULL
 AND d.state='transient_not_accepted' AND d.retry_budget>0 AND d.expires_at>statement_timestamp())
 OR (d.state='claimed' AND d.lease_until>statement_timestamp() AND d.expires_at>statement_timestamp()
 AND a.launch_intent_at IS NULL AND (
 a.decision IS NULL OR (a.decision='granted' AND a.not_after>statement_timestamp())
 OR (a.decision='deferred_no_grant' AND (c.decision->>'RetryAfter')::timestamptz <= statement_timestamp())
 )))
 ORDER BY (e.report_pending IS TRUE) DESC, d.next_eligible_at,d.id LIMIT $1`, limit)
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	defer rows.Close()
	fences := make([]entity.Fence, 0, limit)
	for rows.Next() {
		var f entity.Fence
		if err := rows.Scan(&f.DeliveryID, &f.AttemptID, &f.OwnerID, &f.Generation); err != nil {
			return nil, domain.ErrUnavailable
		}
		fences = append(fences, f)
	}
	if rows.Err() != nil {
		return nil, domain.ErrUnavailable
	}
	return fences, nil
}
