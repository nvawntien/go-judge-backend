package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go-judge-system/services/notification/internal/domain"
)

type rowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

const queryRecipientVersionSQL = `SELECT version FROM recipient_state WHERE recipient_id = $1`

// readRecipientVersion fetches the recipient's current monotonic version within an active transaction.
// Missing recipient_state rows yield version 0 without inserting or mutating state.
func readRecipientVersion(ctx context.Context, q rowQuerier, recipientID uuid.UUID) (int64, error) {
	if q == nil || recipientID == uuid.Nil {
		return 0, domain.ErrUnavailable
	}
	var version int64
	err := q.QueryRow(ctx, queryRecipientVersionSQL, recipientID.String()).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, domain.ErrUnavailable
	}
	return version, nil
}
