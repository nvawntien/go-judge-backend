package http

import (
	"context"
	"errors"
	"go-judge-system/pkg/metrics"
	"net"
	"net/http"
	"sync"

	pkgmiddleware "go-judge-system/pkg/middleware"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/adapter/inbound/http/handler"
	userproblem "go-judge-system/services/problem/internal/adapter/inbound/http/handler/user/problem"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

type Router struct {
	metrics        *metrics.Registry
	ready          chan struct{}
	readyOnce      sync.Once
	engine         *gin.Engine
	userHandler    *handler.UserHandler
	adminHandler   *handler.AdminHandler
	authMiddleware gin.HandlerFunc
	server         *http.Server
	statement      *userproblem.ContestStatementHandler
	routesSet      bool
}

// ConfigureContestStatement is a startup-only binding. The caller supplies the
// owning use case after authenticated native authorities and schema are ready.
func (r *Router) ConfigureContestStatement(usecase userproblem.ContestStatementUseCase) error {
	if r == nil || r.routesSet || usecase == nil || r.statement != nil {
		return errors.New("contest statement binding requires an unconfigured router before startup")
	}
	r.statement = userproblem.NewContestStatementHandler(usecase)
	return nil
}

func NewRouter(
	userHandler *handler.UserHandler,
	adminHandler *handler.AdminHandler,
	authMiddleware gin.HandlerFunc,
	logger *zap.Logger,
) *Router {
	return NewRouterWithMetrics(userHandler, adminHandler, authMiddleware, logger, nil)
}

func NewRouterWithMetrics(userHandler *handler.UserHandler,
	adminHandler *handler.AdminHandler,
	authMiddleware gin.HandlerFunc,
	logger *zap.Logger, registry *metrics.Registry) *Router {
	r := gin.New()
	r.Use(pkgmiddleware.NewRequestMetadataMiddleware())
	r.Use(pkgmiddleware.UnifiedLogger(logger, registry))
	r.Use(pkgmiddleware.Recovery(logger))

	return &Router{
		metrics:        registry,
		ready:          make(chan struct{}),
		engine:         r,
		server:         &http.Server{Handler: r},
		userHandler:    userHandler,
		adminHandler:   adminHandler,
		authMiddleware: authMiddleware,
	}
}

func (r *Router) SetupRoutes() {
	r.routesSet = true
	// Health check — used by Docker HEALTHCHECK / K8s probes
	r.engine.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	v1 := r.engine.Group("/api/v1")
	isUser := pkgmiddleware.RequireRole(rbac.RoleUser)
	isModerator := pkgmiddleware.RequireRole(rbac.RoleModerator)

	v1.GET("/problems", r.userHandler.ListProblems.Handle)
	v1.GET("/problems/:slug", r.userHandler.GetProblem.Handle)
	v1.GET("/me/problems", r.authMiddleware, isUser, r.userHandler.ListProblems.HandlePersonal)
	v1.GET("/me/problems/:slug", r.authMiddleware, isUser, r.userHandler.GetProblem.HandlePersonal)
	v1.GET("/tags", r.userHandler.ListTags.Handle)
	my := v1.Group("/my")
	my.Use(r.authMiddleware)
	{
		my.GET("/problems", isUser, r.userHandler.ListMyProblems.Handle)
	}
	// The default nil handler fails closed with 503. Practice visibility and
	// existing discovery routes retain their independent restrictions.
	v1.GET("/contests/:contest_id/problems/:problem_id/statement", func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
	}, r.authMiddleware, isUser, r.statement.Handle)

	// Admin routes
	admin := v1.Group("/admin")
	admin.Use(r.authMiddleware)
	if r.adminHandler.Dashboard != nil {
		admin.GET("/kpi/problem", r.adminHandler.Dashboard.Get)
	}
	{
		// Problem management
		admin.GET("/problems", isModerator, r.adminHandler.ListProblems.Handle)
		admin.GET("/problems/:problem_id", isUser, r.adminHandler.GetProblem.Handle)
		admin.POST("/problems", isUser, r.adminHandler.CreateProblem.Handle)
		admin.PUT("/problems/:problem_id", isUser, r.adminHandler.UpdateProblem.Handle)
		admin.DELETE("/problems/:problem_id", isUser, r.adminHandler.DeleteProblem.Handle)
		admin.PATCH("/problems/:problem_id/publish", isModerator, r.adminHandler.PublishProblem.Handle)
		admin.PATCH("/problems/:problem_id/hidden", isModerator, r.adminHandler.HiddenProblem.Handle)
		// tag management
		admin.GET("/tags", isModerator, r.adminHandler.ListTags.Handle)
		admin.POST("/tags", isModerator, r.adminHandler.CreateTag.Handle)
		admin.PUT("/tags/:tag_id", isModerator, r.adminHandler.UpdateTag.Handle)
		admin.DELETE("/tags/:tag_id", isModerator, r.adminHandler.DeleteTag.Handle)
		// test case management
		admin.GET("/problems/:problem_id/testcases", isUser, r.adminHandler.GetTestCase.Handle)
		admin.POST("/problems/:problem_id/testcases", isUser, r.adminHandler.UploadTestCase.Handle)
		admin.DELETE("/problems/:problem_id/testcases", isUser, r.adminHandler.DeleteTestCase.Handle)
	}
	if r.metrics != nil {
		for _, route := range r.engine.Routes() {
			r.metrics.RegisterRoute(route.Method, route.Path)
		}
	}
}

func (r *Router) Start(address string) error {
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}
	r.readyOnce.Do(func() {
		if r.ready != nil {
			close(r.ready)
		}
	})
	return r.server.Serve(listener)
}

func (r *Router) Shutdown(ctx context.Context) error {
	if r.server == nil {
		return nil
	}

	if err := r.server.Shutdown(ctx); err != nil {
		return errors.Join(err, r.server.Close())
	}
	return nil
}

func (r *Router) Ready() <-chan struct{} { return r.ready }
