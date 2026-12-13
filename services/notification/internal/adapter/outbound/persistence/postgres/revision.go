package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
)

const revisionSnapshotSQL = `
SELECT state.version, (
	SELECT count(*)
	FROM inbox_items AS item
	WHERE item.recipient_id = state.recipient_id
	  AND item.read_at IS NULL
	  AND ($2::boolean OR item.kind <> $3)
)
FROM recipient_state AS state
WHERE state.recipient_id = $1`

const revisionVersionsSQL = `
SELECT recipient_id, version
FROM recipient_state
WHERE recipient_id = ANY($1::uuid[])`

type revisionDB interface {
	BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error)
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

// RevisionReader shares four owning read slots between snapshots and version batches.
type RevisionReader struct {
	db    revisionDB
	slots chan struct{}
}

var _ outbound.RevisionReader = (*RevisionReader)(nil)

func NewRevisionReader(pool *pgxpool.Pool) *RevisionReader {
	if pool == nil {
		return newRevisionReader(nil)
	}
	return newRevisionReader(pool)
}

func newRevisionReader(db revisionDB) *RevisionReader {
	return &RevisionReader{db: db, slots: make(chan struct{}, 4)}
}

func (r *RevisionReader) acquire(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if r.db == nil {
		return domain.ErrUnavailable
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case r.slots <- struct{}{}:
		return nil
	}
}

func (r *RevisionReader) release() {
	<-r.slots
}

func revisionReadError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return domain.ErrUnavailable
}

// Snapshot reads the owner version and REST-visible unread count at one committed point.
func (r *RevisionReader) Snapshot(ctx context.Context, actor auth.Actor) (entity.Snapshot, error) {
	if err := r.acquire(ctx); err != nil {
		return entity.Snapshot{}, err
	}
	defer r.release()

	tx, err := r.db.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return entity.Snapshot{}, revisionReadError(ctx)
	}
	defer rollback(tx)

	digest := string(entity.ModeratorDigest)
	includeDigest := actor.Visible(actor.UserID, digest)
	var snapshot entity.Snapshot
	err = tx.QueryRow(ctx, revisionSnapshotSQL, actor.UserID, includeDigest, digest).
		Scan(&snapshot.Version, &snapshot.UnreadCount)
	if errors.Is(err, pgx.ErrNoRows) {
		snapshot = entity.Snapshot{}
	} else if err != nil {
		return entity.Snapshot{}, revisionReadError(ctx)
	}
	if err := tx.Commit(ctx); err != nil {
		return entity.Snapshot{}, revisionReadError(ctx)
	}
	return snapshot, nil
}

// Versions reads a batch of owner watermarks in one statement. Missing rows
// are omitted, which is equivalent to version zero. Counts are never polled.
func (r *RevisionReader) Versions(ctx context.Context, owners []uuid.UUID) (map[uuid.UUID]int64, error) {
	versions := make(map[uuid.UUID]int64, len(owners))
	if len(owners) == 0 {
		return versions, nil
	}
	if err := r.acquire(ctx); err != nil {
		return nil, err
	}
	defer r.release()

	ids := make([]pgtype.UUID, len(owners))
	for i, owner := range owners {
		ids[i] = pgtype.UUID{Bytes: owner, Valid: true}
	}
	rows, err := r.db.Query(ctx, revisionVersionsSQL, ids)
	if err != nil {
		return nil, revisionReadError(ctx)
	}
	defer rows.Close()

	for rows.Next() {
		var owner pgtype.UUID
		var version int64
		if err := rows.Scan(&owner, &version); err != nil {
			return nil, revisionReadError(ctx)
		}
		versions[uuid.UUID(owner.Bytes)] = version
	}
	if rows.Err() != nil {
		return nil, revisionReadError(ctx)
	}
	return versions, nil
}
