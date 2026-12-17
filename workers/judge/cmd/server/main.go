package main

import (
	"flag"

	"go-judge-system/pkg/config"
	pkglogger "go-judge-system/pkg/logger"
	"go.uber.org/zap"
)

var (
	version    = "dev"
	buildTime  = "unknown"
	commitSHA  = "unknown"
	configPath = flag.String("config", "/app/config", "path to config directory")
)

func main() {
	bootstrap := pkglogger.NewLogger(config.LoggerConfig{Service: "judge-worker", Version: version}, "release")
	flag.Parse()

	cfg, err := config.LoadConfig(*configPath)
	if err != nil {
		bootstrap.Fatal("Worker lifecycle failed", zap.String("error_type", "runtime"))
	}

	pkglogger.ConfigureIdentity(cfg, "judge-worker", version)
	bootstrap = pkglogger.NewLogger(cfg.Logger, "release")
	app, cleanup, err := InitializeApp(cfg)
	if err != nil {
		bootstrap.Fatal("Worker lifecycle failed", zap.String("error_type", "runtime"))
	}
	defer cleanup()

	topic, poolSize := app.JobConsumer.JobSettings()
	if err := writeRuntimeSettings(cfg, *configPath, topic, poolSize); err != nil {
		app.Logger.Warn("Worker runtime identity unavailable", zap.String("error_type", "configuration"))
	}

	if err := app.Run(); err != nil {
		bootstrap.Fatal("Worker lifecycle failed", zap.String("error_type", "runtime"))
	}

	if err := app.Close(); err != nil {
		bootstrap.Fatal("Worker lifecycle failed", zap.String("error_type", "runtime"))
	}
	if app.ShutdownClean() {
		bootstrap.Info("Service shutdown completed", zap.String("event", "service.shutdown.completed"))
	}
}
