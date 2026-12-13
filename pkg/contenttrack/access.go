package contenttrack

import (
	"time"

	"go-judge-system/pkg/rbac"
)

// Access is an entitlement decision, not permission to bypass authentication,
// ownership, publication, visibility or contest restrictions.
type Access uint8

const (
	// Denied is also the zero value. Unsupported tracks and roles fail closed.
	Denied Access = iota
	Full
	// Teaser permits only an explicitly safe metadata projection, never a full
	// body, Run or Submit. Callers without a safe projection must deny the read.
	Teaser
)

// TrackAccess implements ADR-0007's entitlement policy for supported tracks.
// An empty role represents a Guest and cannot use premiumUntil. Signed-in roles
// and expiry must come from verified identity; this function does not verify it.
// The caller supplies now so expiry is evaluated for each request, even when
// content or signed credentials are cached. No caller may cache this decision
// beyond the premium expiry.
func TrackAccess(track Track, role rbac.Role, premiumUntil, now time.Time) Access {
	if !track.Valid() {
		return Denied
	}
	if role != "" {
		if _, ok := rbac.ParseRole(string(role)); !ok {
			return Denied
		}
	}
	if track == DSA || role == rbac.RoleModerator || role == rbac.RoleAdmin {
		return Full
	}
	if role == rbac.RoleUser && !premiumUntil.IsZero() && now.Before(premiumUntil) {
		return Full
	}
	return Teaser
}
