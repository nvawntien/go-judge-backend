// Package httpapi exposes the assistant over HTTP behind the gateway.
package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	pkgmiddleware "go-judge-system/pkg/middleware"
	"go-judge-system/services/ai/internal/assistant"
	"go-judge-system/services/ai/internal/telemetry"
	"go.uber.org/zap"
)

type Asker interface {
	Ask(ctx context.Context, cred assistant.Credential, question string) (assistant.Result, error)
}

// NewRouter authenticates /api/v1/assistant/ask with the shared gateway-identity
// and logout-all revocation middleware used by the other services.
func NewRouter(asker Asker, revocations auth.LogoutAllIATStore, limiter *assistant.Limiter, log *zap.Logger) *gin.Engine {
	r := gin.New()
	r.Use(pkgmiddleware.NewRequestMetadataMiddleware())
	r.Use(pkgmiddleware.UnifiedLogger(log))
	r.Use(pkgmiddleware.Recovery(log))
	r.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	r.GET("/metrics", gin.WrapH(telemetry.Handler()))
	h := &handler{asker: asker, limiter: limiter, inflight: make(chan struct{}, maxInflight)}
	r.POST("/api/v1/assistant/ask", observeAsk, pkgmiddleware.NewAuthMiddleware(revocations), h.ask)
	return r
}

func NewServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr: addr, Handler: handler,
		ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 10 * time.Second,
		WriteTimeout: requestBudget + 10*time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10,
	}
}
