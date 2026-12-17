package main

import (
	"context"
	"go-judge-system/pkg/config"
	pkglogger "go-judge-system/pkg/logger"
	"go-judge-system/pkg/outbox/kafkasender"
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
	if len(os.Args) == 2 && os.Args[1] == "--follow-sender" {
		if kafkasender.Serve() != nil {
			os.Exit(1)
		}
		return
	}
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
	app, err := InitializeApp(cfg)
	if err != nil {
		bootstrap.Fatal("Service initialization failed", zap.String("error_type", "configuration"))
	}
	// Both graphs are constructed before Run serves any traffic. Reuse the
	// configured process logger/registry rather than detached private metrics.
	private, closePrivate, err := container.NewPrivateRuntimeWithObservability(context.Background(), cfg.Database.User, os.Getenv, app.Logger, app.Registry)
	if err != nil {
		bootstrap.Fatal("Service initialization failed", zap.String("error_type", "private_configuration"))
	}
	defer closePrivate()

	if addr := os.Getenv("AUTH_STATEMENT_LISTEN"); addr != "" {
		stop, err := app.GRPC.ServeStatementLookup(addr, os.Getenv("AUTH_STATEMENT_TLS_DIR"), os.Getenv("STATEMENT_PROBLEM_URI"))
		if err != nil {
			bootstrap.Fatal("Statement lookup unavailable")
		}
		defer stop()
	}
	stopRatings, err := container.ServeRatingAccounts(cfg.Database, app.RankingDirectory)
	if err != nil {
		bootstrap.Fatal("Rating accounts unavailable")
	}
	defer stopRatings()
	app.PrivateGRPC = private
	if err := app.Run(); err != nil {
		app.Logger.Fatal("Service stopped with failure", zap.String("error_type", "runtime"))
	}
	app.Logger.Info("Service shutdown completed", zap.String("event", "service.shutdown.completed"))
}
