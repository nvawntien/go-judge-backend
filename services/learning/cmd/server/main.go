package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/config"
	pkglogger "go-judge-system/pkg/logger"
	"go-judge-system/services/learning/internal/container"
	"go.uber.org/zap"
)

func main() {
	gin.SetMode(gin.ReleaseMode)
	log := pkglogger.NewLogger(config.LoggerConfig{
		Service: "learning-service", Environment: os.Getenv("LOGGER_ENVIRONMENT"), Level: os.Getenv("LOGGER_LEVEL"),
	}, "release")
	defer log.Sync()
	cfg, err := container.LoadProcessConfig(os.Getenv)
	if err != nil {
		log.Fatal("Learning configuration incomplete", zap.String("error_type", "configuration"))
	}
	cfg.Server.Logger = log
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if container.Run(ctx, cfg) != nil {
		log.Fatal("Learning startup/runtime failed", zap.String("error_type", "runtime"))
	}
}
