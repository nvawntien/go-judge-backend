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
// under the same fence. It never rounds or regenerates native identities.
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
	if err := emailCommit(ctx, tx); err != nil {
		return entity.ReminderBinding{}, err
	}
	return binding, nil
}
