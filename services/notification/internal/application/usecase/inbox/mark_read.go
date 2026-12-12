package inbox

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
)

// MarkRead monotonically marks an owned visible notification as read when isRead is true.
func (s *Service) MarkRead(ctx context.Context, actor auth.Actor, notificationID uuid.UUID, isRead bool) (entity.ReadState, error) {
	if err := s.authorize(ctx, actor); err != nil {
		return entity.ReadState{}, err
	}
	if notificationID == uuid.Nil {
		return entity.ReadState{}, ErrInvalidNotificationID
	}
	if !isRead {
		return entity.ReadState{}, ErrInvalidMarkRead
	}

	state, err := s.store.MarkReadOwned(ctx, actor, notificationID)
	if err != nil {
		return entity.ReadState{}, err
	}
	if state.ID != notificationID || state.ReadAt.IsZero() || state.UnreadCount < 0 || state.Version < 0 {
		return entity.ReadState{}, errors.New("notification invalid read state from store")
	}
	return state, nil
}
