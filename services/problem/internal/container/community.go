package container

import (
	"time"

	"go-judge-system/services/problem/internal/adapter/inbound/http/handler/review"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// ProvideCommunityModerationHandler consumes the owner's canonical lookup and
// same-primary UoW/publication adapters. It installs no schema, route or relay.
// Central Wire registration stays Codex1-owned after actual owner readiness.
func ProvideCommunityModerationHandler(lookup community.ReviewLookup, unit outbound.ReviewUnitOfWork, publications outbound.ReviewPublications) (*review.ModerationHandler, error) {
	if lookup == nil || unit == nil || publications == nil {
		return nil, reviewlifecycle.ErrUnavailable
	}
	return review.NewModerationHandler(community.NewModeration(lookup, unit, publications, time.Now)), nil
}
