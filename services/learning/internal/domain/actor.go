package domain

import (
	"strings"
	"time"

	"go-judge-system/pkg/rbac"
)

// Actor is trusted gateway/authentication context, never a learner request body.
// Zero Actor is Guest. Malformed combinations (ID without role or vice versa)
// are rejected independently of the shared entitlement policy.
type Actor struct {
	UserID       string
	Role         rbac.Role
	PremiumUntil time.Time
}

func (a Actor) Valid() bool {
	if a.UserID == "" {
		return a.Role == ""
	}
	_, ok := rbac.ParseRole(string(a.Role))
	return strings.TrimSpace(a.UserID) != "" && ok
}
func (a Actor) SignedIn() bool { return a.Valid() && a.UserID != "" }
func (a Actor) Staff() bool {
	return a.SignedIn() && (a.Role == rbac.RoleModerator || a.Role == rbac.RoleAdmin)
}
