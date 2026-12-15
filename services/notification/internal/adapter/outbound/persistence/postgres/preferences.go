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
	if s.Premium {
		return s.fullPreferences(ctx, id, next)
	}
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
	if e.Kind == entity.PremiumGranted || e.Kind == entity.PremiumExpiring || e.Kind == entity.PremiumExpired {
		var enabled bool
		if tx.QueryRow(ctx, "SELECT premium_enabled FROM recipient_state WHERE recipient_id=$1", e.RecipientID).Scan(&enabled) != nil {
			return false, domain.ErrUnavailable
		}
		p.Premium = &enabled
		return p.Allows(e.Kind), nil
	}
	err := tx.QueryRow(ctx, "SELECT "+preferenceFields+" FROM recipient_state WHERE recipient_id=$1", e.RecipientID).Scan(&p.Followers, &p.Discussions, &p.Publications)
	if err != nil {
		return false, domain.ErrUnavailable
	}
	return p.Allows(e.Kind), nil
}

func (s *InboxStore) fullPreferences(ctx context.Context, id uuid.UUID, next *entity.CommunityPreferences) (entity.CommunityPreferences, error) {
	const fields = preferenceFields + ",premium_enabled"
	var row pgx.Row
	if next == nil {
		row = s.Pool.QueryRow(ctx, "SELECT "+fields+" FROM recipient_state WHERE recipient_id=$1", id)
	} else {
		row = s.Pool.QueryRow(ctx, `INSERT INTO recipient_state(recipient_id,`+fields+`) VALUES($1,$2,$3,$4,coalesce($5,true))
 ON CONFLICT(recipient_id) DO UPDATE SET followers_enabled=excluded.followers_enabled,discussions_enabled=excluded.discussions_enabled,publications_enabled=excluded.publications_enabled,premium_enabled=coalesce($5,recipient_state.premium_enabled)
 RETURNING `+fields, id, next.Followers, next.Discussions, next.Publications, next.Premium)
	}
	var p entity.CommunityPreferences
	var enabled bool
	err := row.Scan(&p.Followers, &p.Discussions, &p.Publications, &enabled)
	if next == nil && errors.Is(err, pgx.ErrNoRows) {
		enabled = true
		return entity.CommunityPreferences{Followers: true, Discussions: true, Publications: true, Premium: &enabled}, nil
	}
	if err != nil {
		return entity.CommunityPreferences{}, domain.ErrUnavailable
	}
	p.Premium = &enabled
	return p, nil
}
