package http

import (
	"errors"

	"github.com/gin-gonic/gin"
	"go-judge-system/services/problem/internal/adapter/inbound/http/handler/review"
)

// RegisterQuizAuthoringRoutes is selected by central composition only after
// owning schema/grants and real authenticated account/solve authorities exist.
func (r *Router) RegisterQuizAuthoringRoutes(h *review.QuizAuthoringHandler) error {
	if r == nil || r.engine == nil || r.authMiddleware == nil || h == nil {
		return errors.New("quiz authoring dependencies unavailable")
	}
	group := r.engine.Group("/api/v1/quizzes")
	group.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() }, r.authMiddleware)
	group.PUT("/:quiz_id/draft", h.SaveDraft)
	group.POST("/:quiz_id/reviews", h.SubmitReview)
	return nil
}

func (r *Router) RegisterCodingRoutes(h *review.CodingHandler) error {
	if r == nil || r.engine == nil || r.authMiddleware == nil || h == nil || h.Service == nil {
		return errors.New("coding review dependencies unavailable")
	}
	r.engine.GET("/api/v1/moderation/interview-reviews", func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() }, r.authMiddleware, h.List)
	r.engine.POST("/api/v1/admin/problems/:problem_id/reviews", func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() }, r.authMiddleware, h.Submit)
	return nil
}
