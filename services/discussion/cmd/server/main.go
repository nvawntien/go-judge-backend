package main

import (
	"context"
	"go-judge-system/pkg/outbox/kafkasender"
	"go-judge-system/services/discussion/internal/container"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--discussion-sender" {
		if kafkasender.Serve() != nil {
			os.Exit(1)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if container.Run(ctx, os.Getenv) != nil {
		os.Exit(1)
	}
}
