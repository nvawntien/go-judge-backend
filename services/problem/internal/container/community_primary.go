package container

import (
	"go-judge-system/services/problem/internal/adapter/inbound/http/handler/review"
	"go-judge-system/services/problem/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"gorm.io/gorm"
)

// ProvidePrimaryCommunityModerationHandler binds canonical reads, command
// recovery and transactional publication to the owning Problem primary. It
// installs no schema, route or relay; central registration requires the owning
// lifecycle schema, grants and publication implementation to be ready.
func ProvidePrimaryCommunityModerationHandler(db *gorm.DB) (*review.ModerationHandler, error) {
	if db == nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	primary, err := db.DB()
	if err != nil || primary == nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	unit, err := postgres.NewReviewUnitOfWork(primary)
	if err != nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	publications, err := postgres.NewReviewPublicationWriter(primary)
	if err != nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	return ProvideCommunityModerationHandler(postgres.NewCommunityReviewLookup(primary), unit, publications)
}
