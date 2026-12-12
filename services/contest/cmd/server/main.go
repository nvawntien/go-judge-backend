package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"go-judge-system/services/contest/internal/runtime"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--outbox-send" {
		if runtime.ServeOutboxSender() != nil {
			os.Exit(1)
		}
		return
	}
	config, err := runtime.ConfigFromEnv()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// Native Problem/Submission adapters are registered centrally by Codex1.
	// Missing dependencies keep scheduling/admitted finalization unavailable.
	if err := runtime.Run(ctx, config, runtime.Dependencies{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
