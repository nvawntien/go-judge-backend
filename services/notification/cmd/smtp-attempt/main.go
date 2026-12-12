// smtp-attempt owns one Notification SMTP exchange and exposes no listener.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	notificationmail "go-judge-system/services/notification/internal/adapter/outbound/mail"
)

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()
	os.Exit(notificationmail.RunAttempt(ctx, os.Stdin, os.Stdout))
}
