package postgres

import (
	"context"
	"time"
)

func (d PublicDirectory) ActiveFollowers(ctx context.Context, id string, at time.Time, limit int) ([]string, error) {
	var ids []string
	err := d.DB.WithContext(ctx).Raw(`SELECT f.follower_id::text FROM user_follows f
 JOIN users a ON a.id=f.user_id JOIN users r ON r.id=f.follower_id
 WHERE a.id=? AND a.is_active AND NOT a.is_suspended AND r.is_active AND NOT r.is_suspended
 AND f.created_at<=? ORDER BY f.follower_id LIMIT ?`, id, at, limit).Scan(&ids).Error
	return ids, err
}
