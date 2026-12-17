package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/cache"
	sharedconfig "go-judge-system/pkg/config"
	pkglogger "go-judge-system/pkg/logger"
	"go-judge-system/services/ai/internal/assistant"
	"go-judge-system/services/ai/internal/config"
	"go-judge-system/services/ai/internal/gateway"
	"go-judge-system/services/ai/internal/httpapi"
	"go-judge-system/services/ai/internal/provider"
	"go-judge-system/services/ai/internal/vectorstore"
	"go.uber.org/zap"
)

func main() {
	gin.SetMode(gin.ReleaseMode)
	log := pkglogger.NewLogger(sharedconfig.LoggerConfig{
		Service: "ai-service", Environment: os.Getenv("LOGGER_ENVIRONMENT"), Level: os.Getenv("LOGGER_LEVEL"),
	}, "release")
	defer log.Sync()
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		log.Fatal("AI configuration invalid", zap.String("error_type", "configuration"), zap.Error(err))
	}
	rdb, err := cache.ConnectRedis(cfg.Redis)
	if err != nil {
		log.Fatal("AI Redis unavailable", zap.String("error_type", "dependency"))
	}
	defer rdb.Close()

	var embedder assistant.Embedder
	var model assistant.Model
	if cfg.APIKey != "" {
		client := provider.NewClient(cfg.BaseURL, cfg.APIKey, cfg.EmbeddingModel, cfg.ChatModel)
		model = client
		if cfg.VectorDBURL == "" {
			embedder = provider.NewEmbeddings(client)
		} else {
			store, err := vectorstore.Open(context.Background(), cfg.VectorDBURL)
			if err != nil {
				log.Warn("AI vector database configuration invalid; using keyword retrieval")
			} else {
				defer store.Close()
				embedder = provider.NewPersistentEmbeddings(client, store)
			}
		}
	} else {
		log.Warn("AI_API_KEY is empty; serving keyword search results only")
	}
	service := assistant.New(gateway.New(cfg.GatewayURL), embedder, model, 0)
	revocations := auth.NewRedisLogoutAllIATStore(rdb, sharedconfig.JWTConfig{})
	limiter := assistant.NewLimiter(httpapi.RateLimit, httpapi.RateWindow, time.Now)
	server := httpapi.NewServer(cfg.Addr, httpapi.NewRouter(service, revocations, limiter, log))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
	}()
	log.Info("AI service listening", zap.String("addr", cfg.Addr))
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal("AI server failed", zap.String("error_type", "runtime"))
	}
}
