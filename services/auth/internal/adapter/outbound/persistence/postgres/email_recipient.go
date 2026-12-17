package postgres

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/application/port/outbound"
	d "go-judge-system/services/auth/internal/domain/emailrecipient"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// EmailRecipientReader must eventually receive a separately accepted bounded
// private-query pool/role. Construction performs no SQL, migration, pool mutation
// or listener activation. Session logging is silent without changing public Auth.
type EmailRecipientReader struct{ db *gorm.DB }

var _ outbound.EmailRecipientReader = (*EmailRecipientReader)(nil)

func NewEmailRecipientReader(db *gorm.DB) (*EmailRecipientReader, error) {
	if db == nil || db.Config == nil {
		return nil, d.ErrUnavailable
	}
	return &EmailRecipientReader{db: db.Session(&gorm.Session{NewDB: true, Logger: logger.Discard})}, nil
}

const emailRecipientQuery = `SELECT is_active IS TRUE AS active, is_suspended IS FALSE AS unsuspended,
CASE WHEN is_active IS TRUE AND is_suspended IS FALSE THEN email ELSE NULL END AS mailbox
FROM users WHERE id = ? LIMIT 1`

func (r *EmailRecipientReader) LookupEmailRecipient(ctx context.Context, id uuid.UUID) (d.Account, error) {
	if ctx.Err() != nil {
		return d.Account{}, ctx.Err()
	}
	if id == uuid.Nil {
		return d.Account{}, d.ErrInvalid
	}
	if r == nil || r.db == nil {
		return d.Account{}, d.ErrUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	var row struct {
		Active, Unsuspended bool
		Mailbox             sql.NullString
	}
	result := r.db.WithContext(ctx).Raw(emailRecipientQuery, id).Scan(&row)
	if ctx.Err() != nil {
		return d.Account{}, ctx.Err()
	}
	if result.Error != nil {
		return d.Account{}, d.ErrUnavailable
	}
	if result.RowsAffected == 0 {
		return d.Account{}, nil
	}
	if result.RowsAffected != 1 {
		return d.Account{}, d.ErrUnavailable
	}
	account := d.Account{Active: row.Active, Unsuspended: row.Unsuspended}
	// Defense in depth: no ineligible mailbox crosses even the owning port.
	if account.Active && account.Unsuspended && row.Mailbox.Valid {
		account.Mailbox = row.Mailbox.String
	}
	return account, nil
}
