package usecase

import (
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/entity"
	"time"
)

func ValidateStoredTrack(p *entity.Problem) error {
	if p == nil || !p.Track.Valid() {
		return domain.ErrInvalidInput
	}
	return nil
}

// Problem package and draft management are staff-only on paid tracks.
// Membership authorizes practice, never privileged content management.
func AuthorizeProblemMutation(track contenttrack.Track, role rbac.Role) error {
	if track != contenttrack.DSA && (!role.AtLeast(rbac.RoleModerator) || contenttrack.TrackAccess(track, role, time.Time{}, time.Now()) != contenttrack.Full) {
		return domain.ErrForbidden
	}
	return nil
}

func CatalogTrackSelection(req *contenttrack.Track, staff bool) (outbound.CatalogTracks, error) {
	result := outbound.CatalogTracks{AllowPremium: staff}
	if req != nil {
		if !req.Valid() {
			return result, domain.ErrInvalidInput
		}
		result.Track = *req
	}
	return result, nil
}
