package http

import (
	"context"
	"go-judge-system/pkg/metrics"
	"net"
	"net/http"
	"sync"

	"go-judge-system/services/auth/internal/adapter/inbound/http/handler"
	membershiphandler "go-judge-system/services/auth/internal/adapter/inbound/http/handler/membership"
	userhandler "go-judge-system/services/auth/internal/adapter/inbound/http/handler/user"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	pkgmiddleware "go-judge-system/pkg/middleware"
	"go-judge-system/pkg/rbac"
)

type Router struct {
	metrics    *metrics.Registry
	ready      chan struct{}
	readyOnce  sync.Once
	engine     *gin.Engine
	auth       *handler.AuthHandler
	user       *handler.UserHandler
	admin      *handler.AdminHandler
	membership *membershiphandler.Handler
	follow     *userhandler.FollowHandler
	middleware gin.HandlerFunc
	server     *http.Server
}

func (r *Router) RegisterFollow(handler *userhandler.FollowHandler) { r.follow = handler }

func NewRouterWithMembership(authHandler *handler.AuthHandler, userHandler *handler.UserHandler, adminHandler *handler.AdminHandler, authMiddleware gin.HandlerFunc, logger *zap.Logger, registry *metrics.Registry, membership *membershiphandler.Handler) *Router {
	router := NewRouterWithMetrics(authHandler, userHandler, adminHandler, authMiddleware, logger, registry)
	router.membership = membership
	return router
}

func NewRouter(authHandler *handler.AuthHandler, userHandler *handler.UserHandler, adminHandler *handler.AdminHandler, authMiddleware gin.HandlerFunc, logger *zap.Logger) *Router {
	return NewRouterWithMetrics(authHandler, userHandler, adminHandler, authMiddleware, logger, nil)
}

func NewRouterWithMetrics(authHandler *handler.AuthHandler, userHandler *handler.UserHandler, adminHandler *handler.AdminHandler, authMiddleware gin.HandlerFunc, logger *zap.Logger, registry *metrics.Registry) *Router {
	r := gin.New()
	r.Use(pkgmiddleware.NewRequestMetadataMiddleware())
	r.Use(pkgmiddleware.UnifiedLogger(logger, registry))
	r.Use(pkgmiddleware.Recovery(logger))

	return &Router{
		metrics:    registry,
		ready:      make(chan struct{}),
		engine:     r,
		auth:       authHandler,
		user:       userHandler,
		admin:      adminHandler,
		middleware: authMiddleware,
	}
}

func (r *Router) SetupRoutes() {
	// Health check — used by Docker HEALTHCHECK / K8s probes
	r.engine.GET("/health", func(c *gin.Context) {
		c.JSON(200, gin.H{"status": "ok"})
	})

	isAdmin := pkgmiddleware.RequireRole(rbac.RoleAdmin)

	// auth api
	auth := r.engine.Group("/api/v1/auth")
	{
		auth.POST("/register", r.auth.Register.Handle)
		auth.POST("/login", r.auth.Login.Handle)
		auth.POST("/logout", r.middleware, r.auth.Logout.Handle)
		auth.POST("/logout-all", r.middleware, r.auth.LogoutAll.Handle)
		auth.POST("/refresh-token", r.auth.RefreshToken.Handle)

		email := auth.Group("/email")
		{
			email.POST("/verify", r.auth.VerifyEmail.Handle)
			email.POST("/resend-verification", r.auth.ResendVerification.Handle)
		}

		password := auth.Group("/password")
		{
			password.POST("/forgot", r.auth.ForgotPassword.Handle)
			password.POST("/reset", r.auth.ResetPassword.Handle)
			password.PUT("/change", r.middleware, r.auth.ChangePassword.Handle)
		}
	}

	me := r.engine.Group("/api/v1/me", r.middleware)
	{
		me.GET("", r.user.GetMe.Handle)
		me.PATCH("/profile", r.user.UpdateProfile.Handle)
		me.POST("/avatar", r.user.UploadAvatar.Handle)
		if r.follow != nil {
			me.GET("/following/:username", r.follow.State)
			me.PUT("/following/:username", r.follow.Add)
			me.DELETE("/following/:username", r.follow.Remove)
		}
		if r.membership != nil {
			me.GET("/membership", r.membership.Self)
			me.POST("/membership/checkout", r.membership.Checkout)
		}
	}

	user := r.engine.Group("/api/v1/users")
	{
		user.GET("/search", r.user.SearchPublicUsers.Handle)
		user.GET("/:username/profile", r.user.GetProfile.Handle)
		if r.follow != nil {
			user.GET("/:username/connections", r.follow.List)
		}
	}

	if r.user != nil && r.user.UploadAvatar != nil {
		r.engine.GET("/api/v1/avatars/users/:user_id/:filename", r.user.UploadAvatar.Serve)
	}

	// admin api
	admin := r.engine.Group("/api/v1/admin", r.middleware)
	{
		admin.GET("/kpi/auth", isAdmin, r.admin.Dashboard.Get)
		admin.GET("/users", isAdmin, r.admin.Users.List)
		admin.GET("/users/:user_id", isAdmin, r.admin.Users.Get)
		admin.PATCH("/users/:user_id/suspension", isAdmin, r.admin.Users.SetSuspension)
		admin.PUT("/users/:user_id/role", isAdmin, r.admin.AssignRole.Handle)
		if r.membership != nil {
			admin.GET("/users/:user_id/membership", isAdmin, r.membership.Admin)
			admin.POST("/users/:user_id/membership", isAdmin, r.membership.Grant)
			admin.DELETE("/users/:user_id/membership", isAdmin, r.membership.Revoke)
		}
	}
	if r.metrics != nil {
		for _, route := range r.engine.Routes() {
			r.metrics.RegisterRoute(route.Method, route.Path)
		}
	}
}

func (r *Router) Start(address string) error {
	r.server = &http.Server{
		Addr:    address,
		Handler: r.engine,
	}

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

	return r.server.Shutdown(ctx)
}

func (r *Router) Ready() <-chan struct{} { return r.ready }
