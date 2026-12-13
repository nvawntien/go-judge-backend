package main

import (
	"context"
	"crypto/tls"
	"errors"
	"log"

	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/container"
)

func validateInAppReports(getenv func(string) string, version int) error {
	switch getenv("NOTIFICATION_ENABLE_INAPP_REPORTS") {
	case "", "false":
		return nil
	case "true":
		if version == postgres.DeliverySchemaVersion && getenv("NOTIFICATION_SCHEMA_VERSION") == "5" && getenv("NOTIFICATION_ENABLE_FEATURES") == "inbox,realtime" {
			return nil
		}
	}
	return errors.New("Notification InApp reporting requires Inbox/Realtime and the Delivery schema")
}

func enableInAppReports(ctx context.Context, app *container.App, pool *pgxpool.Pool, getenv func(string) string) error {
	identity, err := tls.LoadX509KeyPair(getenv("NOTIFICATION_INAPP_TLS_CERT_FILE"), getenv("NOTIFICATION_INAPP_TLS_KEY_FILE"))
	if err != nil {
		return err
	}
	target := getenv("NOTIFICATION_INAPP_CONTEST_TARGET")
	config, err := privateAuthorityTLS(target, getenv("NOTIFICATION_INAPP_CONTEST_CA_FILE"), identity)
	if err != nil {
		return err
	}
	return app.EnableInAppReports(ctx, pool, target, config, func() { log.Print("Notification InApp outcome recovery incomplete") })
}
