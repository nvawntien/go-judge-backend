package main

import (
	"context"
	"errors"
	"io/fs"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	notificationKafka "go-judge-system/services/notification/internal/adapter/inbound/kafka"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/container"
)

func validateReminderIntakeSelection(getenv func(string) string, version int) error {
	switch getenv("NOTIFICATION_ENABLE_REMINDER_INTAKE") {
	case "", "false":
		return nil
	case "true":
		if version == postgres.DeliverySchemaVersion && getenv("NOTIFICATION_ENABLE_FEATURES") == "inbox,realtime" && getenv("KAFKA_TLS_ENABLED") == "true" {
			return nil
		}
	}
	return errors.New("Notification Reminder intake requires Inbox/Realtime, Delivery schema and authenticated Kafka")
}

func enableReminderIntake(ctx context.Context, app *container.App, pool *pgxpool.Pool, assets fs.FS, getenv func(string) string) error {
	startup, stop := context.WithTimeout(ctx, 5*time.Second)
	defer stop()
	group, err := notificationKafka.OpenReminderGroup(startup, notificationBrokerProfile(getenv))
	if err != nil {
		return err
	}
	return app.EnableReminderIntake(ctx, startup, pool, assets, group)
}
