package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"go-judge-system/services/contest/internal/adapter/outbound/problem"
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
	deps := runtime.Dependencies{}
	if addr := os.Getenv("CONTEST_PROBLEM_ADDRESS"); addr != "" {
		client, closeClient, err := problem.Connect(addr, os.Getenv("CONTEST_PROBLEM_TLS_DIR"))
		if err != nil {
			fmt.Fprintln(os.Stderr, "cannot configure Problem reservation transport")
			os.Exit(1)
		}
		defer closeClient()
		deps.Problem = client
	}
	if err := runtime.Run(ctx, config, deps); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
