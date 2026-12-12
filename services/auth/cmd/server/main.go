package main

import (
	"context"
	"go-judge-system/pkg/config"
	pkglogger "go-judge-system/pkg/logger"
	"go-judge-system/services/auth/internal/adapter/outbound/mail"
	"go-judge-system/services/auth/internal/container"
	"go.uber.org/zap"
	"os"
)

// Build metadata is set by the Auth image build for release traceability.
// Structured records use the embedded revision through process-owned configuration.
var (
	version   = "dev"
	buildTime = "unknown"
	commitSHA = "unknown"
)

func main() {
	bootstrap := pkglogger.NewLogger(config.LoggerConfig{Service: "auth-service", Version: version}, "release")
	cfg, err := config.LoadServerConfig()
	if err != nil {
		bootstrap.Fatal("Service initialization failed", zap.String("error_type", "configuration"))
	}
	if err := mail.ValidateConfig(cfg.SMTP, cfg.App, cfg.Server); err != nil {
		bootstrap.Fatal("Service initialization failed", zap.String("error_type", "configuration"))
	}

	pkglogger.ConfigureIdentity(cfg, "auth-service", version)
	bootstrap = pkglogger.NewLogger(cfg.Logger, "release")
	private, closePrivate, err := container.NewPrivateRuntime(context.Background(), cfg.Database.User, os.Getenv)
	if err != nil {
		bootstrap.Fatal("Service initialization failed", zap.String("error_type", "private_configuration"))
	}
	defer closePrivate()
	app, err := InitializeApp(cfg)
	if err != nil {
		bootstrap.Fatal("Service initialization failed", zap.String("error_type", "configuration"))
	}

	app.PrivateGRPC = private
	if err := app.Run(); err != nil {
		app.Logger.Fatal("Service stopped with failure", zap.String("error_type", "runtime"))
	}
	app.Logger.Info("Service shutdown completed", zap.String("event", "service.shutdown.completed"))
}
