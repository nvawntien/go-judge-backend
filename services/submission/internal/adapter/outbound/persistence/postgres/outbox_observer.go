package postgres

import (
	"context"
	"database/sql"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"go-judge-system/services/submission/internal/domain/entity"
	"gorm.io/gorm"
)

type outboxObserver struct{ db *gorm.DB }

func NewOutboxObserver(db *gorm.DB) outbound.OutboxObserver { return &outboxObserver{db} }
func (o *outboxObserver) Observe(ctx context.Context) (outbound.OutboxObservation, error) {
	var row struct {
		Pending, Exhausted int64
		Oldest             sql.NullTime
	}
	// The explicit read-only transaction also protects this telemetry boundary
	// from accidentally acquiring application-write authority in a future query.
	err := o.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return tx.Raw(`SELECT COUNT(*) AS pending, COUNT(*) FILTER (WHERE retry_count >= 5) AS exhausted, MIN(created_at) AS oldest FROM outbox_messages WHERE status = ?`, entity.OutboxStatusPending).Scan(&row).Error
	}, &sql.TxOptions{ReadOnly: true})
	result := outbound.OutboxObservation{Pending: row.Pending, Exhausted: row.Exhausted}
	if row.Oldest.Valid {
		result.Oldest = &row.Oldest.Time
	}
	return result, err
}
