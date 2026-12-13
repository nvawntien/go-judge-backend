package http

import (
	"errors"

	"github.com/gin-gonic/gin"
	"go-judge-system/services/problem/internal/adapter/inbound/http/handler/review"
)

// RegisterCommunityModeratorReadRoutes opts into staff reads only. Central
// composition owns readiness and registration; this does not activate a gateway.
// Call once before SetupRoutes/start so existing metrics see these routes.
func (r *Router) RegisterCommunityModeratorReadRoutes(h *review.ModeratorReadHandler) error {
	if r == nil || r.engine == nil || r.authMiddleware == nil || h == nil {
		return errors.New("moderator read route dependencies unavailable")
	}
	group := r.engine.Group("/api/v1/content-reviews")
	group.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() }, r.authMiddleware)
	group.GET("", h.Queue)
	group.GET("/:review_id", h.Detail)
	return nil
}

// RegisterDecisionHistoryRoute uses the same revocation guard for authors and staff.
func (r *Router) RegisterDecisionHistoryRoute(h *review.GetModerationDecisionHandler) error {
	if r == nil || r.engine == nil || r.authMiddleware == nil || h == nil {
		return errors.New("decision history dependencies unavailable")
	}
	r.engine.GET("/api/v1/content-reviews/:review_id/decisions/:decision_id",
		func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() }, r.authMiddleware, h.Handle)
	return nil
}
