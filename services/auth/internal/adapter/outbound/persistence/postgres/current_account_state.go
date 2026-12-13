package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain/accountstate"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type CurrentAccountStateReader struct{ db *gorm.DB }

var _ outbound.CurrentAccountStateReader = (*CurrentAccountStateReader)(nil)

func NewCurrentAccountStateReader(db *gorm.DB) (*CurrentAccountStateReader, error) {
	if db == nil || db.Config == nil {
		return nil, accountstate.ErrUnavailable
	}
	return &CurrentAccountStateReader{db: db.Session(&gorm.Session{NewDB: true, Logger: logger.Discard})}, nil
}

const currentAccountStateQuery = `SELECT is_active IS TRUE AS active, is_suspended IS FALSE AS unsuspended
FROM public.users WHERE id = ? LIMIT 1`

func (r *CurrentAccountStateReader) ReadCurrentAccountState(ctx context.Context, id uuid.UUID) (accountstate.Current, error) {
	if err := ctx.Err(); err != nil {
		return accountstate.Current{}, err
	}
	if id == uuid.Nil {
		return accountstate.Current{}, accountstate.ErrInvalidIdentity
	}
	if r == nil || r.db == nil {
		return accountstate.Current{}, accountstate.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var row struct{ Active, Unsuspended bool }
	result := r.db.WithContext(ctx).Raw(currentAccountStateQuery, id).Scan(&row)
	if ctx.Err() != nil {
		return accountstate.Current{}, ctx.Err()
	}
	if result.Error != nil || result.RowsAffected > 1 {
		return accountstate.Current{}, accountstate.ErrUnavailable
	}
	if result.RowsAffected == 0 {
		return accountstate.Current{}, nil
	}
	return accountstate.Current{Known: true, Active: row.Active, Suspended: !row.Unsuspended}, nil
}
