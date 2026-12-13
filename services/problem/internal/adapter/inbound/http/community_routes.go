package http

import (
	"errors"

	"github.com/gin-gonic/gin"
	"go-judge-system/services/problem/internal/adapter/inbound/http/handler/review"
)

// RegisterCommunityModerationRoutes is selected by central composition only
// after owning schema/lookup/UoW/publications/relay readiness. Default Wire is
// unchanged. Call once before SetupRoutes/start so existing metrics see routes.
func (r *Router) RegisterCommunityModerationRoutes(h *review.ModerationHandler) error {
	if r == nil || r.engine == nil || r.authMiddleware == nil || h == nil {
		return errors.New("moderation route dependencies unavailable")
	}
	group := r.engine.Group("/api/v1/content-reviews")
	group.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() }, r.authMiddleware)
	group.POST("/:review_id/claim", h.Claim)
	group.POST("/:review_id/decisions", h.Decide)
	return nil
}
