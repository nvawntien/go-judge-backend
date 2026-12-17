package container

import (
	"go-judge-system/services/problem/internal/adapter/inbound/http/handler/review"
	"go-judge-system/services/problem/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/problem/internal/application/usecase/community"
	usecase "go-judge-system/services/problem/internal/application/usecase/review"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"gorm.io/gorm"
)

// ProvideCommunityModeratorReadHandler uses the existing owning primary and
// schema. Central composition registers it alongside the existing commands;
// this constructor installs no routes, schema, background work or authority.
func ProvideCommunityModeratorReadHandler(db *gorm.DB) (*review.ModeratorReadHandler, error) {
	if db == nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	primary, err := db.DB()
	if err != nil || primary == nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	return review.NewModeratorReadHandler(community.NewModeratorReads(postgres.NewModeratorReadStore(primary))), nil
}

func ProvideDecisionHistoryHandler(db *gorm.DB) (*review.GetModerationDecisionHandler, error) {
	if db == nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	primary, err := db.DB()
	if err != nil || primary == nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	return review.NewGetModerationDecisionHandler(usecase.NewGetModerationDecision(postgres.NewModerationDetailRepository(primary), usecase.CurrentAccess{})), nil
}
