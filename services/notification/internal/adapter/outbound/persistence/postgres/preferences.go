package postgres

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

const preferenceFields = "followers_enabled,discussions_enabled,publications_enabled"

func (s *InboxStore) CommunityPreferences(ctx context.Context, id uuid.UUID, next *entity.CommunityPreferences) (entity.CommunityPreferences, error) {
	var row pgx.Row
	if next == nil {
		row = s.Pool.QueryRow(ctx, "SELECT "+preferenceFields+" FROM recipient_state WHERE recipient_id=$1", id)
	} else {
		row = s.Pool.QueryRow(ctx, `INSERT INTO recipient_state(recipient_id,`+preferenceFields+`) VALUES($1,$2,$3,$4)
 ON CONFLICT(recipient_id) DO UPDATE SET followers_enabled=excluded.followers_enabled,discussions_enabled=excluded.discussions_enabled,publications_enabled=excluded.publications_enabled
 RETURNING `+preferenceFields, id, next.Followers, next.Discussions, next.Publications)
	}
	var p entity.CommunityPreferences
	err := row.Scan(&p.Followers, &p.Discussions, &p.Publications)
	if next == nil && errors.Is(err, pgx.ErrNoRows) {
		return entity.CommunityPreferences{Followers: true, Discussions: true, Publications: true}, nil
	}
	if err != nil {
		return entity.CommunityPreferences{}, domain.ErrUnavailable
	}
	return p, nil
}

// Called under the recipient_state row lock before recording any target.
// A suppressed event still receives the durable fact receipt.
func (w moderationEffectWriter) allow(ctx context.Context, tx pgx.Tx, e entity.Effect) (bool, error) {
	if !w.community {
		return true, nil
	}
	var p entity.CommunityPreferences
	err := tx.QueryRow(ctx, "SELECT "+preferenceFields+" FROM recipient_state WHERE recipient_id=$1", e.RecipientID).Scan(&p.Followers, &p.Discussions, &p.Publications)
	if err != nil {
		return false, domain.ErrUnavailable
	}
	return p.Allows(e.Kind), nil
}
