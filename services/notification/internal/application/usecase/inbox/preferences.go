package inbox

import (
	"context"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
)

type Preferences struct {
	Inbox *Service
	Store outbound.PreferenceStore
}

func (p Preferences) Apply(ctx context.Context, actor auth.Actor, next *entity.CommunityPreferences) (entity.CommunityPreferences, error) {
	if err := p.Inbox.authorize(ctx, actor); err != nil {
		return entity.CommunityPreferences{}, err
	}
	return p.Store.CommunityPreferences(ctx, actor.UserID, next)
}
