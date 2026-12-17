// Package http registers Learning HTTP routes and middleware.
package http

import (
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/metrics"
	pkgmiddleware "go-judge-system/pkg/middleware"
	adminhandler "go-judge-system/services/learning/internal/adapter/inbound/http/handler/admin"
	"go-judge-system/services/learning/internal/adapter/inbound/http/handler/common"
	userhandler "go-judge-system/services/learning/internal/adapter/inbound/http/handler/user"
	"go-judge-system/services/learning/internal/application/port/inbound"
	"go.uber.org/zap"
	"time"
)

// NewRouter requires verified gateway authentication middleware for private routes.
// Public handlers always use Guest, regardless of preexisting claims or headers.
func NewRouter(svc inbound.LearningUseCase, private gin.HandlerFunc) *gin.Engine {
	return NewRouterWithLogger(svc, private, zap.NewNop())
}
func NewRouterWithLogger(svc inbound.LearningUseCase, private gin.HandlerFunc, log *zap.Logger) *gin.Engine {
	return NewRouterWithMetrics(svc, private, log, nil)
}
func NewRouterWithMetrics(svc inbound.LearningUseCase, private gin.HandlerFunc, log *zap.Logger, registry *metrics.Registry) *gin.Engine {
	return NewRouterWithHandlers(userhandler.NewHandler(svc, time.Now), adminhandler.NewHandler(svc, time.Now), private, log, registry)
}
func newRouter(svc inbound.LearningUseCase, private gin.HandlerFunc, now func() time.Time) *gin.Engine {
	return newRouterWithLogger(svc, private, now, zap.NewNop())
}
func newRouterWithLogger(svc inbound.LearningUseCase, private gin.HandlerFunc, now func() time.Time, log *zap.Logger) *gin.Engine {
	return NewRouterWithHandlers(userhandler.NewHandler(svc, now), adminhandler.NewHandler(svc, now), private, log, nil)
}

// NewRouterWithHandlers accepts explicitly composed handler groups for Wire.
func NewRouterWithHandlers(user *userhandler.Handler, admin *adminhandler.Handler, private gin.HandlerFunc, log *zap.Logger, registry *metrics.Registry) *gin.Engine {
	return NewActivityRouter(user, admin, nil, nil, private, log, registry)
}

func NewActivityRouter(user *userhandler.Handler, admin *adminhandler.Handler, awards *userhandler.Achievements, profile *userhandler.ProfileActivity, private gin.HandlerFunc, log *zap.Logger, registry *metrics.Registry) *gin.Engine {
	if user == nil || admin == nil || private == nil || log == nil {
		panic("learning HTTP requires handlers, verified private middleware and logger")
	}
	r := gin.New()
	r.Use(pkgmiddleware.NewRequestMetadataMiddleware())
	r.Use(pkgmiddleware.UnifiedLogger(log, registry))
	r.Use(pkgmiddleware.Recovery(log))
	r.Use(requestBudget())
	public := r.Group("/api/v1/learning/roadmaps")
	public.GET("", user.PublicCatalog)
	public.GET("/:id", user.PublicRoadmap)
	public.GET("/:id/nodes/:node", user.PublicNode)
	me := r.Group("/api/v1/me/learning", private, common.RequireClaims(false))
	me.GET("/roadmaps", user.PersonalCatalog)
	me.GET("/roadmaps/:id", user.PersonalRoadmap)
	me.GET("/roadmaps/:id/nodes/:node", user.PersonalNode)
	if profile != nil {
		me.GET("/profile-activity", profile.Read)
	}
	if awards != nil {
		me.GET("/achievements", awards.Read)
	}
	me.GET("/continue", user.ContinueLearning)
	me.PUT("/roadmaps/:id/follow", user.Follow)
	me.POST("/roadmaps/:id/nodes/:node/reading", user.MarkReading)
	staff := r.Group("/api/v1/admin/learning", private, common.RequireClaims(true))
	staff.GET("/templates", admin.Templates)
	staff.POST("/roadmaps", admin.Create)
	staff.GET("/roadmaps/:id", admin.Definition)
	staff.PUT("/roadmaps/:id", admin.Update)
	if registry != nil {
		for _, route := range r.Routes() {
			registry.RegisterRoute(route.Method, route.Path)
		}
	}
	return r
}
