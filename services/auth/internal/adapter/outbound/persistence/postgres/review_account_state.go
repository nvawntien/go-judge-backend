package postgres

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain/accountstate"
	"gorm.io/gorm"
	"time"
)

var _ outbound.ReviewAccountStateReader = (*CurrentAccountStateReader)(nil)

// One primary statement supplies both MVCC account state and database statement
// time. The left join retains an authoritative negative observation when absent.
const reviewAccountStateQuery = `SELECT statement_timestamp() AS observed_at,
u.id IS NOT NULL AS known, u.is_active IS TRUE AS active,
u.is_suspended IS FALSE AS unsuspended
FROM (VALUES (1)) AS observation(one)
LEFT JOIN public.users u ON u.id = ?`

func (r *CurrentAccountStateReader) ObserveCurrentAccountState(ctx context.Context, id uuid.UUID) (accountstate.Current, time.Time, error) {
	if err := ctx.Err(); err != nil {
		return accountstate.Current{}, time.Time{}, err
	}
	if id == uuid.Nil {
		return accountstate.Current{}, time.Time{}, accountstate.ErrInvalidIdentity
	}
	if r == nil || r.db == nil || r.db.Statement == nil {
		return accountstate.Current{}, time.Time{}, accountstate.ErrUnavailable
	}
	// A caller transaction could retain an older MVCC snapshot while this
	// statement supplies a new timestamp. Only a fresh owning pool read is valid.
	if _, inTransaction := r.db.Statement.ConnPool.(gorm.TxCommitter); inTransaction {
		return accountstate.Current{}, time.Time{}, accountstate.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var rows []struct {
		ObservedAt                 time.Time
		Known, Active, Unsuspended bool
	}
	result := r.db.WithContext(ctx).Raw(reviewAccountStateQuery, id).Scan(&rows)
	if ctx.Err() != nil {
		return accountstate.Current{}, time.Time{}, ctx.Err()
	}
	if result.Error != nil || result.RowsAffected != 1 || len(rows) != 1 || rows[0].ObservedAt.IsZero() {
		return accountstate.Current{}, time.Time{}, accountstate.ErrUnavailable
	}
	row := rows[0]
	return accountstate.Current{Known: row.Known, Active: row.Active, Suspended: !row.Unsuspended}, row.ObservedAt.UTC(), nil
}
