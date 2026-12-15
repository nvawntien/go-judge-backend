package outbound

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain/entity"
)

type PreferenceStore interface {
	CommunityPreferences(context.Context, uuid.UUID, *entity.CommunityPreferences) (entity.CommunityPreferences, error)
}
