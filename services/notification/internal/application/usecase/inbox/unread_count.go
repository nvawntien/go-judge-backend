package inbox

import (
	"context"
	"errors"

	"go-judge-system/services/notification/internal/domain/auth"
)

// UnreadCountResult holds the actor's authoritative unread count and recipient version.
type UnreadCountResult struct {
	UnreadCount int64
	Version     int64
}

// CountUnread returns the authenticated actor's visible unread count and coherent recipient version.
func (s *Service) CountUnread(ctx context.Context, actor auth.Actor) (UnreadCountResult, error) {
	if err := s.authorize(ctx, actor); err != nil {
		return UnreadCountResult{}, err
	}

	snap, err := s.store.CountUnread(ctx, actor)
	if err != nil {
		return UnreadCountResult{}, err
	}
	if snap.UnreadCount < 0 || snap.Version < 0 {
		return UnreadCountResult{}, errors.New("notification negative unread count metric")
	}

	return UnreadCountResult{
		UnreadCount: snap.UnreadCount,
		Version:     snap.Version,
	}, nil
}
