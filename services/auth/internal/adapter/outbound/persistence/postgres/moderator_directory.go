package postgres

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	d "go-judge-system/services/auth/internal/domain/directory"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ModeratorDirectoryStore is dormant until the candidate owning migration,
// grants, dedicated bounded Auth DB pool and startup-version changes are reviewed.
// It does not create schema or share Notification's database/pool.
type ModeratorDirectoryStore struct {
	db              *gorm.DB
	daily, retained int
	// Constructor-fixed DB clock expressions. Only same-package disposable SQL
	// tests replace them; no request/config/session/GUC clock override exists.
	nowExpr, observedExpr string
}

func NewModeratorDirectoryStore(db *gorm.DB, daily, retained int) (*ModeratorDirectoryStore, error) {
	if db == nil || daily < 1 || daily > 16 || retained < daily || retained > 4096 {
		return nil, d.ErrInvalid
	}
	// Scoped SQL logging is disabled: query bindings include private UUID populations.
	return &ModeratorDirectoryStore{db: db.Session(&gorm.Session{Logger: logger.Discard}), daily: daily, retained: retained, nowExpr: "clock_timestamp()", observedExpr: "statement_timestamp()"}, nil
}

type directoryRow struct {
	SnapshotID, RequestID        uuid.UUID
	Caller                       string
	DueAt, ObservedAt, ExpiresAt time.Time
	PageSize                     int
	MemberJSON                   string
	SigningKeyID                 string
	RecipientCount               sql.NullInt64
	PopulationErasedAt           sql.NullTime
}

func (s *ModeratorDirectoryStore) Snapshot(ctx context.Context, b d.Binding, create bool) (result d.Snapshot, err error) {
	if b.PageSize == 0 {
		b.PageSize = 100
	}
	limit := d.PopulationLimit(b.PageSize)
	if limit == 0 {
		return d.Snapshot{}, d.ErrInvalid
	}
	if decoded, e := hex.DecodeString(b.SigningKeyID); e != nil || len(decoded) != 32 {
		return d.Snapshot{}, d.ErrInvalid
	}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// READ COMMITTED is deliberate: after waiting for the dedicated directory
		// lock, later statements must see another committed request/capacity claim.
		// Population itself is captured in ONE statement/snapshot below.
		if e := tx.Exec("SELECT pg_advisory_xact_lock(795033,15)").Error; e != nil {
			return e
		}
		var row directoryRow
		found := tx.Raw(`SELECT request_id,snapshot_id,caller,due_at,page_size,observed_at,expires_at,to_json(member_ids)::text AS member_json,signing_key_id,recipient_count,population_erased_at FROM auth_moderator_snapshots WHERE request_id=?`, b.RequestID).Scan(&row)
		if found.Error != nil {
			return found.Error
		}
		// Erasure is durable evidence, not a condition that a regressed clock
		// can undo. Never return, recreate or repopulate this request identity.
		if found.RowsAffected > 0 && row.PopulationErasedAt.Valid {
			return d.ErrBinding
		}
		var now time.Time
		if e := tx.Raw("SELECT " + s.nowExpr).Scan(&now).Error; e != nil {
			return e
		}
		if found.RowsAffected > 0 {
			if row.Caller != b.Caller || row.PageSize != b.PageSize || row.SigningKeyID != b.SigningKeyID || !row.DueAt.Equal(b.DueAt) || !now.Before(row.ExpiresAt) {
				return d.ErrBinding
			}
		} else {
			if !create || now.Before(b.DueAt) || !now.Before(b.DueAt.Add(15*time.Minute)) {
				return d.ErrBinding
			}
			var total, daily int64
			if e := tx.Raw("SELECT count(*) FROM auth_moderator_snapshots").Scan(&total).Error; e != nil {
				return e
			}
			if e := tx.Raw("SELECT count(*) FROM auth_moderator_snapshots WHERE caller=? AND due_at=?", b.Caller, b.DueAt).Scan(&daily).Error; e != nil {
				return e
			}
			if total >= int64(s.retained) || daily >= int64(s.daily) {
				return d.ErrCapacity
			}
			var population struct {
				ObservedAt time.Time
				MemberJSON string
			}
			if e := tx.Raw(fmt.Sprintf(`SELECT %s AS observed_at,coalesce(json_agg(id ORDER BY id),'[]'::json)::text AS member_json FROM (SELECT id FROM users WHERE is_active IS TRUE AND is_suspended IS FALSE AND role IN ('moderator','admin') ORDER BY id LIMIT ?) eligible`, s.observedExpr), limit+1).Scan(&population).Error; e != nil {
				return e
			}
			var members []uuid.UUID
			if e := json.Unmarshal([]byte(population.MemberJSON), &members); e != nil {
				return d.ErrUnavailable
			}
			if len(members) > limit {
				return d.ErrCapacity
			}
			row = directoryRow{RequestID: b.RequestID, SnapshotID: uuid.New(), Caller: b.Caller, DueAt: b.DueAt, PageSize: b.PageSize, SigningKeyID: b.SigningKeyID, ObservedAt: population.ObservedAt, ExpiresAt: b.DueAt.Add(15 * time.Minute), MemberJSON: population.MemberJSON, RecipientCount: sql.NullInt64{Int64: int64(len(members)), Valid: true}}
			if row.ObservedAt.Before(b.DueAt) || !row.ObservedAt.Before(row.ExpiresAt) {
				return d.ErrBinding
			}
			if e := tx.Exec(`INSERT INTO auth_moderator_snapshots(request_id,snapshot_id,caller,due_at,page_size,observed_at,expires_at,signing_key_id,recipient_count,member_ids) VALUES(?,?,?,?,?,?,?,?,?,ARRAY(SELECT jsonb_array_elements_text(?::jsonb)::uuid))`, row.RequestID, row.SnapshotID, row.Caller, row.DueAt, row.PageSize, row.ObservedAt, row.ExpiresAt, row.SigningKeyID, len(members), row.MemberJSON).Error; e != nil {
				return e
			}
		}
		var members []uuid.UUID
		if e := json.Unmarshal([]byte(row.MemberJSON), &members); e != nil {
			return d.ErrUnavailable
		}
		if members == nil || !row.RecipientCount.Valid || row.RecipientCount.Int64 < 0 || row.RecipientCount.Int64 != int64(len(members)) {
			return d.ErrUnavailable
		}
		if len(members) > limit {
			return d.ErrCapacity
		}
		result = d.Snapshot{ID: row.SnapshotID, Binding: b, ObservedAt: row.ObservedAt, ExpiresAt: row.ExpiresAt, Members: members}
		return nil
	}, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		if ctx.Err() != nil {
			return d.Snapshot{}, ctx.Err()
		}
		for _, safe := range []error{d.ErrBinding, d.ErrCapacity} {
			if errors.Is(err, safe) {
				return d.Snapshot{}, safe
			}
		}
		return d.Snapshot{}, d.ErrUnavailable
	}
	return result, nil
}
