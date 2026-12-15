package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

func NewPremiumMailCommunityStore(pool *pgxpool.Pool) *ModerationStore {
	return &ModerationStore{pool: pool, community: true, premiumMail: true}
}

type PremiumMailStore struct{ Pool *pgxpool.Pool }

func (s PremiumMailStore) Pending(ctx context.Context) (entity.PremiumMail, bool, error) {
	var p entity.PremiumMail
	err := s.Pool.QueryRow(ctx, `SELECT m.inbox_id,m.recipient_id,m.term_id,m.notice,m.expires_at
 FROM premium_mail m JOIN inbox_items i ON i.id=m.inbox_id AND i.recipient_id=m.recipient_id
 WHERE m.attempt_id IS NULL ORDER BY i.created_at,m.inbox_id LIMIT 1`).Scan(&p.InboxID, &p.RecipientID, &p.TermID, &p.Notice, &p.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return p, false, nil
	}
	if err != nil {
		return entity.PremiumMail{}, false, domain.ErrUnavailable
	}
	return p, true, nil
}

func (s PremiumMailStore) Admit(ctx context.Context, p entity.PremiumMail, f entity.Fence, eligible bool) (bool, error) {
	if f.DeliveryID != p.InboxID || f.AttemptID == uuid.Nil || f.OwnerID == uuid.Nil || f.Generation != 1 {
		return false, domain.ErrConflict
	}
	// Lock the same preference row as Inbox admission. A consumed attempt is
	// never returned to another worker, including after ambiguous commit.
	var send bool
	err := s.Pool.QueryRow(ctx, `WITH preference AS (
 SELECT premium_enabled FROM recipient_state WHERE recipient_id=$1 FOR UPDATE
 )
 UPDATE premium_mail m SET owner_id=$2,attempt_id=$3,
 outcome=CASE WHEN $4 AND preference.premium_enabled AND
 (CASE WHEN m.notice='expired' THEN clock_timestamp()>=m.expires_at ELSE clock_timestamp()<m.expires_at END)
 THEN NULL ELSE 'suppressed' END
 FROM preference WHERE m.recipient_id=$1 AND m.inbox_id=$5 AND m.term_id=$6
 AND m.notice=$7 AND m.expires_at=$8 AND m.attempt_id IS NULL RETURNING m.outcome IS NULL`, p.RecipientID, f.OwnerID, f.AttemptID, eligible, p.InboxID, p.TermID, p.Notice, p.ExpiresAt).Scan(&send)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, domain.ErrUnavailable
	}
	return send, nil
}

func (s PremiumMailStore) Finish(ctx context.Context, f entity.Fence, o entity.Outcome) error {
	if f.Generation != 1 || !o.ValidFor(entity.Email) || o == entity.NotStarted {
		return domain.ErrConflict
	}
	result, err := s.Pool.Exec(ctx, `UPDATE premium_mail SET outcome=$1 WHERE inbox_id=$2 AND owner_id=$3 AND attempt_id=$4 AND outcome IS NULL`, string(o), f.DeliveryID, f.OwnerID, f.AttemptID)
	if err != nil {
		return domain.ErrUnavailable
	}
	if result.RowsAffected() != 1 {
		return domain.ErrConflict
	}
	return nil
}
