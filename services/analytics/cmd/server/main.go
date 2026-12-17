package main

import (
	"context"

	"go-judge-system/services/analytics/internal/container"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if container.Run(ctx, os.Getenv) != nil {
		os.Exit(1)
	}
}
