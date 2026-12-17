package postgres

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
)

const MaxPageLimit = 100

var ErrInvalidPagination = errors.New("notification invalid pagination")

const (
	queryInboxCountsSQL = `SELECT COUNT(*)::bigint, COUNT(*) FILTER (WHERE read_at IS NULL)::bigint
FROM inbox_items
WHERE recipient_id = $1
  AND ($2::boolean OR kind <> 'moderator_digest')`

	queryInboxUnreadCountSQL = `SELECT COUNT(*)::bigint
FROM inbox_items
WHERE recipient_id = $1
  AND read_at IS NULL
  AND ($2::boolean OR kind <> 'moderator_digest')`

	queryInboxPageSQL = `SELECT id, recipient_id, kind, occurred_at, created_at, read_at,
       content_kind, content_id, review_id, decision_id, reason_category,
       contest_id, schedule_revision, starts_at,
       batch_date, problem_count, quiz_count
FROM inbox_items
WHERE recipient_id = $1
  AND ($2::boolean OR kind <> 'moderator_digest')
ORDER BY created_at DESC, id DESC
LIMIT $3 OFFSET $4`
)

var readOnlyRepeatableRead = pgx.TxOptions{
	IsoLevel:   pgx.RepeatableRead,
	AccessMode: pgx.ReadOnly,
}

type readTx interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// InboxStore implements Notification-owned inbox read/list queries against notification_db.
type InboxStore struct {
	Premium bool
	Pool    *pgxpool.Pool
	beginTx func(context.Context, pgx.TxOptions) (readTx, error)
}

// NewInboxStore returns an InboxStore backed by pool.
func NewInboxStore(pool *pgxpool.Pool) *InboxStore {
	return &InboxStore{Pool: pool}
}

func rollbackReadTx(tx readTx) {
	if tx == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_ = tx.Rollback(ctx)
}

func (s *InboxStore) beginSnapshotTx(ctx context.Context) (readTx, error) {
	if s == nil || ctx == nil || ctx.Err() != nil {
		return nil, domain.ErrUnavailable
	}
	if s.beginTx != nil {
		tx, err := s.beginTx(ctx, readOnlyRepeatableRead)
		if err != nil || tx == nil {
			return nil, domain.ErrUnavailable
		}
		return tx, nil
	}
	if s.Pool == nil {
		return nil, domain.ErrUnavailable
	}
	tx, err := s.Pool.BeginTx(ctx, readOnlyRepeatableRead)
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	return tx, nil
}

func validateActor(actor auth.Actor) (bool, error) {
	if !actor.TrustedIngress || actor.UserID == uuid.Nil {
		return false, domain.ErrUnauthenticated
	}
	switch actor.Role {
	case auth.User:
		return false, nil
	case auth.Moderator, auth.Admin:
		return true, nil
	default:
		return false, domain.ErrForbidden
	}
}

func validatePagination(page, limit int) (int64, error) {
	if page < 1 || limit < 1 || limit > MaxPageLimit {
		return 0, ErrInvalidPagination
	}
	pMinus1 := int64(page - 1)
	lim64 := int64(limit)
	if pMinus1 > math.MaxInt64/lim64 {
		return 0, ErrInvalidPagination
	}
	return pMinus1 * lim64, nil
}

// ListOwned reads one REPEATABLE READ snapshot of the actor's visible inbox page, totals, unread count and version.
func (s *InboxStore) ListOwned(ctx context.Context, actor auth.Actor, page, limit int) (entity.Snapshot, error) {
	includeDigest, err := validateActor(actor)
	if err != nil {
		return entity.Snapshot{}, err
	}
	offset, err := validatePagination(page, limit)
	if err != nil {
		return entity.Snapshot{}, err
	}
	tx, err := s.beginSnapshotTx(ctx)
	if err != nil {
		return entity.Snapshot{}, err
	}
	defer rollbackReadTx(tx)

	version, err := readRecipientVersion(ctx, tx, actor.UserID)
	if err != nil {
		return entity.Snapshot{}, err
	}

	var total, unreadCount int64
	if err = tx.QueryRow(ctx, queryInboxCountsSQL, actor.UserID.String(), includeDigest).Scan(&total, &unreadCount); err != nil {
		return entity.Snapshot{}, domain.ErrUnavailable
	}

	items := []entity.Item{}
	if total > 0 && offset < total {
		items, err = queryInboxItems(ctx, tx, actor.UserID, includeDigest, limit, offset)
		if err != nil {
			return entity.Snapshot{}, err
		}
	}

	if err = tx.Commit(ctx); err != nil {
		return entity.Snapshot{}, domain.ErrUnavailable
	}
	return entity.Snapshot{
		Items:       items,
		Page:        page,
		Limit:       limit,
		Total:       total,
		UnreadCount: unreadCount,
		Version:     version,
	}, nil
}

// CountUnread reads one REPEATABLE READ snapshot of the actor's visible unread count and recipient version.
func (s *InboxStore) CountUnread(ctx context.Context, actor auth.Actor) (entity.Snapshot, error) {
	includeDigest, err := validateActor(actor)
	if err != nil {
		return entity.Snapshot{}, err
	}
	tx, err := s.beginSnapshotTx(ctx)
	if err != nil {
		return entity.Snapshot{}, err
	}
	defer rollbackReadTx(tx)

	version, err := readRecipientVersion(ctx, tx, actor.UserID)
	if err != nil {
		return entity.Snapshot{}, err
	}

	var unreadCount int64
	if err = tx.QueryRow(ctx, queryInboxUnreadCountSQL, actor.UserID.String(), includeDigest).Scan(&unreadCount); err != nil {
		return entity.Snapshot{}, domain.ErrUnavailable
	}

	if err = tx.Commit(ctx); err != nil {
		return entity.Snapshot{}, domain.ErrUnavailable
	}
	return entity.Snapshot{
		UnreadCount: unreadCount,
		Version:     version,
	}, nil
}

func queryInboxItems(ctx context.Context, tx readTx, recipientID uuid.UUID, includeDigest bool, limit int, offset int64) ([]entity.Item, error) {
	rows, err := tx.Query(ctx, queryInboxPageSQL, recipientID.String(), includeDigest, limit, offset)
	if err != nil {
		return nil, domain.ErrUnavailable
	}
	defer rows.Close()

	items := make([]entity.Item, 0, limit)
	for rows.Next() {
		item, scanErr := scanInboxItem(rows)
		if scanErr != nil {
			return nil, domain.ErrUnavailable
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return nil, domain.ErrUnavailable
	}
	rows.Close()
	return items, nil
}

func scanInboxItem(rows pgx.Rows) (entity.Item, error) {
	var (
		id, recipientID                   pgtype.UUID
		kindStr                           string
		occurredAt, createdAt             time.Time
		readAt, startsAt                  pgtype.Timestamptz
		contentKind, contentID, reasonCat pgtype.Text
		reviewID, decisionID, contestID   pgtype.UUID
		scheduleRevision, problemCount    pgtype.Int8
		quizCount                         pgtype.Int8
		batchDate                         pgtype.Date
	)
	if err := rows.Scan(
		&id, &recipientID, &kindStr, &occurredAt, &createdAt, &readAt,
		&contentKind, &contentID, &reviewID, &decisionID, &reasonCat,
		&contestID, &scheduleRevision, &startsAt,
		&batchDate, &problemCount, &quizCount,
	); err != nil {
		return entity.Item{}, err
	}
	if !id.Valid || !recipientID.Valid {
		return entity.Item{}, errors.New("missing item identity")
	}
	kind := entity.Kind(kindStr)
	if !validInboxKind(kind) {
		return entity.Item{}, errors.New("unexpected inbox item kind")
	}
	item := entity.Item{
		ID:          uuid.UUID(id.Bytes),
		RecipientID: uuid.UUID(recipientID.Bytes),
		Kind:        kind,
		OccurredAt:  occurredAt.UTC(),
		CreatedAt:   createdAt.UTC(),
		Reference: entity.Reference{
			ContentKind:      textOrEmpty(contentKind),
			Subject:          textOrEmpty(contentID),
			ReasonCategory:   textOrEmpty(reasonCat),
			ReviewID:         uuidOrNil(reviewID),
			DecisionID:       uuidOrNil(decisionID),
			ContestID:        uuidOrNil(contestID),
			ScheduleRevision: int8OrZero(scheduleRevision),
			ProblemCount:     int8OrZero(problemCount),
			QuizCount:        int8OrZero(quizCount),
		},
	}
	if readAt.Valid {
		t := readAt.Time.UTC()
		item.ReadAt = &t
	}
	if startsAt.Valid {
		item.Reference.StartsAt = startsAt.Time.UTC()
	}
	if batchDate.Valid {
		item.Reference.BatchDate = batchDate.Time.Format("2006-01-02")
	}
	return item, nil
}

func validInboxKind(kind entity.Kind) bool {
	switch kind {
	case entity.DiscussionApproved, entity.DiscussionChangesRequested, entity.DiscussionRejected, entity.DiscussionPublished, entity.DiscussionLiked, entity.DiscussionCommented, entity.DiscussionReplied, entity.PremiumGranted, entity.PremiumExpiring, entity.PremiumExpired, entity.UserFollowed, entity.DesignGraded, entity.PrecheckFailed,
		entity.ModerationApproved,
		entity.ModerationChangesRequested,
		entity.ModerationRejected,
		entity.ModeratorDigest,
		entity.ContestStartingSoon:
		return true
	default:
		return false
	}
}

func textOrEmpty(v pgtype.Text) string {
	if !v.Valid {
		return ""
	}
	return v.String
}

func uuidOrNil(v pgtype.UUID) uuid.UUID {
	if !v.Valid {
		return uuid.Nil
	}
	return uuid.UUID(v.Bytes)
}

func int8OrZero(v pgtype.Int8) int64 {
	if !v.Valid {
		return 0
	}
	return v.Int64
}
