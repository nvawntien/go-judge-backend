package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"go-judge-system/services/learning/internal/container"
)

func main() {
	cfg, err := container.LoadProcessConfig(os.Getenv)
	if err != nil {
		log.Fatal("Learning configuration incomplete; check required service inputs")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if container.Run(ctx, cfg) != nil {
		log.Fatal("Learning startup/runtime failed; verify schema, role, TLS and dependencies")
	}
}
