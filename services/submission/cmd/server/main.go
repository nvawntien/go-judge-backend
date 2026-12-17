package main

import (
	"context"
	"go-judge-system/pkg/config"
	pkglogger "go-judge-system/pkg/logger"
	"go-judge-system/services/submission/internal/container"
	"go.uber.org/zap"
	"os"
)

var (
	version   = "dev"
	buildTime = "unknown"
	commitSHA = "unknown"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--contest-judged-sender" {
		if container.ServeJudgedSender() != nil {
			os.Exit(1)
		}
		return
	}
	bootstrap := pkglogger.NewLogger(config.LoggerConfig{Service: "submission-service", Version: version}, "release")
	cfg, err := config.LoadServerConfig()
	if err != nil {
		bootstrap.Fatal("Service initialization failed", zap.String("error_type", "configuration"))
	}

	pkglogger.ConfigureIdentity(cfg, "submission-service", version)
	bootstrap = pkglogger.NewLogger(cfg.Logger, "release")
	app, err := InitializeApp(cfg)
	if err != nil {
		bootstrap.Fatal("Service initialization failed", zap.String("error_type", "configuration"))
	}
	defer func() {
		if err := app.Close(); err != nil {
			app.Logger.Error("Service cleanup failed", zap.String("error_type", "shutdown"))
		} else {
			app.Logger.Info("Service shutdown completed", zap.String("event", "service.shutdown.completed"))
		}
	}()

	if err := app.ConfigureReviewSolves(context.Background(), os.Getenv); err != nil {
		_ = app.Close()
		app.Logger.Fatal("Service initialization failed", zap.String("error_type", "private_review_solves"))
	}
	if err := app.Run(); err != nil {
		app.Logger.Fatal("Service stopped with failure", zap.String("error_type", "runtime"))
	}
}
