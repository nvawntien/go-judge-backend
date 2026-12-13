package postgres

import (
	"context"
	"errors"
	"sort"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
)

var _ outbound.InboxStore = (*InboxStore)(nil)

const (
	queryLockRecipientStateSQL = `SELECT version
FROM recipient_state
WHERE recipient_id = $1
FOR UPDATE`

	queryLockOwnedVisibleItemSQL = `SELECT read_at
FROM inbox_items
WHERE id = $1
  AND recipient_id = $2
  AND ($3::boolean OR kind <> 'moderator_digest')
FOR UPDATE`

	updateInboxItemReadAtSQL = `UPDATE inbox_items
SET read_at = now()
WHERE id = $1
  AND recipient_id = $2
  AND read_at IS NULL
  AND ($3::boolean OR kind <> 'moderator_digest')
RETURNING read_at`

	bumpRecipientVersionSQL = `UPDATE recipient_state
SET version = version + 1
WHERE recipient_id = $1
RETURNING version`
)

var readCommittedReadWrite = pgx.TxOptions{
	IsoLevel:   pgx.ReadCommitted,
	AccessMode: pgx.ReadWrite,
}

func (s *InboxStore) beginReadCommittedTx(ctx context.Context) (readTx, error) {
	if s == nil || ctx == nil || ctx.Err() != nil {
		return nil, domain.ErrUnavailable
	}
	if s.beginTx != nil {
		tx, err := s.beginTx(ctx, readCommittedReadWrite)
		if err != nil || tx == nil {
			return nil, domain.ErrUnavailable
		}
		return tx, nil
	}
	if s.Pool == nil {
		return nil, domain.ErrUnavailable
	}
	tx, err := s.Pool.BeginTx(ctx, readCommittedReadWrite)
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	return tx, nil
}

func lockRecipientState(ctx context.Context, q rowQuerier, recipientID uuid.UUID) (int64, error) {
	if q == nil || recipientID == uuid.Nil {
		return 0, domain.ErrUnavailable
	}
	var version int64
	err := q.QueryRow(ctx, queryLockRecipientStateSQL, recipientID.String()).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domain.ErrNotFound
	}
	if err != nil {
		return 0, domain.ErrUnavailable
	}
	return version, nil
}

// lockRecipientStates locks recipient_state rows in ascending UUID order to prevent deadlocks
// whenever multiple recipients must be locked within one transaction.
func lockRecipientStates(ctx context.Context, q rowQuerier, recipientIDs ...uuid.UUID) (map[uuid.UUID]int64, error) {
	if q == nil {
		return nil, domain.ErrUnavailable
	}
	ordered := make([]uuid.UUID, 0, len(recipientIDs))
	seen := make(map[uuid.UUID]struct{}, len(recipientIDs))
	for _, id := range recipientIDs {
		if id == uuid.Nil {
			return nil, domain.ErrUnavailable
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		ordered = append(ordered, id)
	}
	sort.Slice(ordered, func(i, j int) bool {
		return ordered[i].String() < ordered[j].String()
	})

	versions := make(map[uuid.UUID]int64, len(ordered))
	for _, id := range ordered {
		version, err := lockRecipientState(ctx, q, id)
		if err != nil {
			return nil, err
		}
		versions[id] = version
	}
	return versions, nil
}

// MarkReadOwned idempotently marks a visible owned notification read inside a READ COMMITTED transaction.
// It locks recipient_state before inspecting or updating inbox_items, preserves the first read_at,
// increments recipient version only on the first unread->read transition, and returns the current
// coherent unread_count and version observed under the recipient lock.
func (s *InboxStore) MarkReadOwned(ctx context.Context, actor auth.Actor, notificationID uuid.UUID) (entity.ReadState, error) {
	includeDigest, err := validateActor(actor)
	if err != nil {
		return entity.ReadState{}, err
	}
	if notificationID == uuid.Nil {
		return entity.ReadState{}, domain.ErrNotFound
	}

	tx, err := s.beginReadCommittedTx(ctx)
	if err != nil {
		return entity.ReadState{}, err
	}
	defer rollbackReadTx(tx)

	version, err := lockRecipientState(ctx, tx, actor.UserID)
	if err != nil {
		return entity.ReadState{}, err
	}

	var existingReadAt pgtype.Timestamptz
	err = tx.QueryRow(ctx, queryLockOwnedVisibleItemSQL, notificationID.String(), actor.UserID.String(), includeDigest).Scan(&existingReadAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return entity.ReadState{}, domain.ErrNotFound
	}
	if err != nil {
		return entity.ReadState{}, domain.ErrUnavailable
	}

	var firstReadAt time.Time
	if existingReadAt.Valid {
		if existingReadAt.Time.IsZero() {
			return entity.ReadState{}, domain.ErrUnavailable
		}
		firstReadAt = existingReadAt.Time.UTC()
	} else {
		var updatedReadAt pgtype.Timestamptz
		err = tx.QueryRow(ctx, updateInboxItemReadAtSQL, notificationID.String(), actor.UserID.String(), includeDigest).Scan(&updatedReadAt)
		if err != nil || !updatedReadAt.Valid || updatedReadAt.Time.IsZero() {
			return entity.ReadState{}, domain.ErrUnavailable
		}
		firstReadAt = updatedReadAt.Time.UTC()

		err = tx.QueryRow(ctx, bumpRecipientVersionSQL, actor.UserID.String()).Scan(&version)
		if err != nil {
			return entity.ReadState{}, domain.ErrUnavailable
		}
	}

	var unreadCount int64
	if err = tx.QueryRow(ctx, queryInboxUnreadCountSQL, actor.UserID.String(), includeDigest).Scan(&unreadCount); err != nil {
		return entity.ReadState{}, domain.ErrUnavailable
	}
	if unreadCount < 0 || version < 0 {
		return entity.ReadState{}, domain.ErrUnavailable
	}

	if err = tx.Commit(ctx); err != nil {
		return entity.ReadState{}, domain.ErrUnavailable
	}
	return entity.ReadState{
		ID:          notificationID,
		ReadAt:      firstReadAt,
		UnreadCount: unreadCount,
		Version:     version,
	}, nil
}
