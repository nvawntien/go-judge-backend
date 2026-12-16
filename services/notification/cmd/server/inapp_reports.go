package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"log"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/container"
)

func validateInAppReports(getenv func(string) string, version int) error {
	switch getenv("NOTIFICATION_ENABLE_INAPP_ADMISSION") {
	case "", "false":
	case "true":
		if (version != postgres.AdmissionSchemaVersion && version != postgres.SocialSchemaVersion && !postgres.SupportsCommunity(version)) || getenv("NOTIFICATION_ENABLE_REMINDER_INTAKE") != "true" || getenv("NOTIFICATION_ENABLE_INAPP_REPORTS") != "true" || getenv("NOTIFICATION_ADMISSION_DATABASE_URL") == "" || getenv("NOTIFICATION_ADMISSION_CLOCK_FILE") == "" {
			return errors.New("incomplete InApp admission profile")
		}
	default:
		return errors.New("invalid InApp admission selection")
	}
	switch getenv("NOTIFICATION_ENABLE_INAPP_REPORTS") {
	case "", "false":
		return nil
	case "true":
		if deliveryProfile(getenv, version) && getenv("NOTIFICATION_ENABLE_FEATURES") == "inbox,realtime" {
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
	var writer *postgres.AdmissionWriter
	if getenv("NOTIFICATION_ENABLE_INAPP_ADMISSION") == "true" {
		startup, cancel := context.WithTimeout(ctx, 4*time.Second)
		defer cancel()
		db, err := postgres.OpenAdmissionWriter(startup, getenv("NOTIFICATION_ADMISSION_DATABASE_URL"))
		if err != nil {
			return err
		}
		path := getenv("NOTIFICATION_ADMISSION_CLOCK_FILE")
		writer = &postgres.AdmissionWriter{Primary: pool, Writer: db, Health: func(context.Context) (postgres.AdmissionClock, error) {
			var h postgres.AdmissionClock
			raw, err := os.ReadFile(path)
			if err != nil || len(raw) > 1024 || json.Unmarshal(raw, &h) != nil {
				return postgres.AdmissionClock{}, errors.New("invalid primary clock evidence")
			}
			return h, nil
		}}
		if err = writer.Ready(startup); err != nil {
			db.Close()
			return err
		}
	}
	err = app.EnableInAppReports(ctx, pool, target, config, writer, func() { log.Print("Notification InApp outcome recovery incomplete") })
	if err != nil && writer != nil {
		writer.Writer.Close()
	}
	return err
}

func deliveryProfile(getenv func(string) string, version int) bool {
	schema := getenv("NOTIFICATION_SCHEMA_VERSION")
	return (version == postgres.DeliverySchemaVersion && schema == "5") || (version == postgres.AdmissionSchemaVersion && schema == "6") || (((version == postgres.SocialSchemaVersion && schema == "7") || (version == postgres.CommunitySchemaVersion && schema == "8" || version == postgres.PremiumSchemaVersion && schema == "9" || version == postgres.DesignSchemaVersion && schema == "11")) && getenv("NOTIFICATION_ENABLE_FOLLOW") == "true")
}
