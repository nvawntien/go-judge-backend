package http

import (
	"errors"
	stdhttp "net/http"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/metrics"
	"go-judge-system/services/problem/internal/adapter/inbound/http/handler"
	quizhttp "go-judge-system/services/problem/internal/adapter/inbound/http/handler/quiz"
	"go.uber.org/zap"
)

// NewRouterWithQuiz is prepared for the owning cutover. Default Wire continues
// using NewRouterWithMetrics until schema/publication/gateway readiness.
func NewRouterWithQuiz(user *handler.UserHandler, admin *handler.AdminHandler,
	authenticated gin.HandlerFunc, logger *zap.Logger, registry *metrics.Registry,
	quizzes *quizhttp.Handler) (*Router, error) {
	r := NewRouterWithMetrics(user, admin, authenticated, logger, registry)
	if err := r.RegisterQuizRoutes(quizzes); err != nil {
		return nil, err
	}
	return r, nil
}

// RegisterQuizRoutes must run once, before SetupRoutes/start. Authentication
// uses the existing gateway trust boundary, never a second raw-header parser.
func (r *Router) RegisterQuizRoutes(quizzes *quizhttp.Handler) error {
	if r == nil || r.engine == nil || r.authMiddleware == nil || quizzes == nil {
		return errors.New("quiz route dependencies unavailable")
	}
	routes := r.engine.Group("/api/v1/quizzes")
	routes.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store"); c.Next() })
	routes.GET("/:quiz_id", func(c *gin.Context) {
		if c.GetHeader("X-User-ID") != "" {
			r.authMiddleware(c)
			return
		}
		c.Next()
	}, quizzes.Detail)
	r.engine.GET("/api/v1/me/quizzes/:quiz_id", r.authMiddleware, quizzes.Detail)
	routes.POST("/:quiz_id/answers", r.authMiddleware, quizzes.Answer)
	return nil
}

// ServeHTTP exposes the same engine used by Start for standard HTTP composition.
func (r *Router) ServeHTTP(w stdhttp.ResponseWriter, req *stdhttp.Request) {
	r.engine.ServeHTTP(w, req)
}
