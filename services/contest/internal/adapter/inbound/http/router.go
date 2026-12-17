package http

import (
	"go-judge-system/pkg/rankings"
	"go-judge-system/pkg/rankings/transport"

	"context"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/middleware"
	"go-judge-system/services/contest/internal/adapter/inbound/http/handler"
	"go-judge-system/services/contest/internal/adapter/inbound/http/handler/admin"
	"go-judge-system/services/contest/internal/adapter/inbound/http/handler/user"
	"go-judge-system/services/contest/internal/application"
)

type Services struct {
	Board          transport.Reader
	Focus          *application.Focus
	RatingQueries  *application.RatingQueries
	Queries        *application.Queries
	Management     *application.Management
	Core           *application.Core
	Results        *application.Results
	ProtectedReady bool
}

func NewRouter(s Services, authenticate gin.HandlerFunc, ready func(context.Context) error) *gin.Engine {
	return NewRouterWithMetrics(s, authenticate, ready, zap.NewNop(), nil)
}

func NewRouterWithMetrics(s Services, authenticate gin.HandlerFunc, ready func(context.Context) error, log *zap.Logger, registry *metrics.Registry) *gin.Engine {
	r := gin.New()
	r.Use(
		middleware.NewRequestMetadataMiddleware(),
		middleware.UnifiedLogger(log, registry),
		middleware.Recovery(log),
		boundRequest,
	)

	users := user.NewHandler(s.Queries, s.Core, s.Results, s.ProtectedReady)
	admins := admin.NewHandler(s.Queries, s.Management, s.Results, s.ProtectedReady)

	r.GET("/healthz", requireSchema(ready), handler.Health(s.Focus != nil))
	v1 := r.Group("/api/v1")
	v1.GET("/contests", users.ListContests)
	v1.GET("/contests/:contest_id", users.GetContest)
	v1.GET("/contests/:contest_id/standings", users.GetStandings)

	ratings := user.Ratings{Queries: s.RatingQueries}
	v1.GET("/contests/:contest_id/ratings", ratings.Contest)
	v1.GET("/contest-ratings/users/:user_id", ratings.Current)
	v1.GET("/contest-ratings/users/:user_id/history", ratings.History)

	protected := v1.Group("", requireProtectedAccess(s.ProtectedReady, authenticate), requireCanonicalClaims)
	if s.Board != nil {
		transport.Register(v1, protected.Group("/me"), s.Board, rankings.ELO)
	}
	protected.GET("/contests/:contest_id/registration", users.GetRegistration)
	protected.POST("/contests/:contest_id/registrations", users.Register)

	if s.Focus != nil {
		focus := user.Focus{UseCase: s.Focus}
		protected.POST("/contests/:contest_id/tab-switches", focus.Report)
		protected.GET("/moderation/contests/:contest_id/tab-switches", focus.Review)
	}
	management := protected.Group("/admin/contests", requireAdmin)
	management.GET("", admins.ListContests)
	management.GET("/:contest_id", admins.GetContest)
	management.GET("/:contest_id/corrections", admins.ListCorrections)
	management.POST("", admins.CreateContest)
	management.PATCH("/:contest_id", admins.EditContest)
	management.POST("/:contest_id/schedule", admins.ScheduleContest)

	if registry != nil {
		for _, route := range r.Routes() {
			registry.RegisterRoute(route.Method, route.Path)
		}
	}
	return r
}
