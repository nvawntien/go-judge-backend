package http

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/middleware"
	"go-judge-system/services/notification/internal/adapter/inbound/http/handler"
	"go-judge-system/services/notification/internal/adapter/inbound/http/handler/inbox"
	"go-judge-system/services/notification/internal/adapter/inbound/http/handler/realtime"
	"go.uber.org/zap"
)

// NewRouter is the single business route registry. Verified gateway ingress and
// signed stream admission remain in their owning handlers/application services.
func NewRouter(list *inbox.ListNotificationsHandler, count *inbox.GetUnreadCountHandler,
	read *inbox.MarkReadHandler, ticket *realtime.TicketHandler, events http.Handler,
	logger *zap.Logger, registry *metrics.Registry, preferences ...*inbox.PreferencesHandler,
) *gin.Engine {
	router := gin.New()
	router.RedirectTrailingSlash = false
	router.Use(middleware.NewRequestMetadataMiddleware())
	router.Use(middleware.UnifiedLogger(logger, registry))
	router.Use(middleware.Recovery(logger))
	router.Use(rejectEncodedRealtimeSeparator)
	router.NoRoute(handler.RoutingFallback)
	router.GET("/api/v1/notifications", list.Handle)
	if len(preferences) == 1 && preferences[0] != nil {
		router.GET("/api/v1/notifications/community-preferences", preferences[0].Handle)
		router.PATCH("/api/v1/notifications/community-preferences", preferences[0].Handle)
	}
	router.GET("/api/v1/notifications/unread-count", count.Handle)
	router.PATCH("/api/v1/notifications/:notification_id/read", read.Handle)
	router.POST("/api/v1/notifications/events/ticket", ticket.Handle)
	router.GET("/events/notifications", realtime.GinStream(events))
	for _, route := range router.Routes() {
		registry.RegisterRoute(route.Method, route.Path)
	}
	return router
}

func rejectEncodedRealtimeSeparator(c *gin.Context) {
	// The previous net/http mux matched each segment before decoding it.
	switch c.Request.URL.Path {
	case "/api/v1/notifications/events/ticket", "/events/notifications":
		if strings.Contains(strings.ToLower(c.Request.URL.RawPath), "%2f") {
			c.Abort()
			http.NotFound(c.Writer, c.Request)
		}
	}
}
