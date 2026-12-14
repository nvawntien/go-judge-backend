package common

import (
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/learning/internal/domain"
	"strings"
)

const actorKey = "learning.actor"

// RequireClaims deliberately replaces shared RequireRole: Learning requires a
// nonblank account ID and exact authentication required / operation forbidden
// payloads. RequireRole checks neither the ID nor these payloads.
// RequireClaims consumes verified claims without trusting inbound identity headers.
func RequireClaims(staff bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims, ok := auth.GetClaims(c)
		if !ok || strings.TrimSpace(claims.UserID) == "" {
			response.HandleError(c, response.NewAppError(response.CodeUnauthorized, "authentication required", nil))
			return
		}
		role, ok := rbac.ParseRole(string(claims.Role))
		if !ok || (staff && role != rbac.RoleModerator && role != rbac.RoleAdmin) {
			response.HandleError(c, response.NewAppError(response.CodeForbidden, "operation forbidden", nil))
			return
		}
		c.Set(actorKey, domain.Actor{UserID: claims.UserID, Role: role, PremiumUntil: claims.PremiumUntil})
		c.Next()
	}
}
func Actor(c *gin.Context, private bool) domain.Actor {
	if !private {
		return domain.Actor{}
	}
	return c.MustGet(actorKey).(domain.Actor)
}
