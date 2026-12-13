package main

import (
	"testing"

	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
)

func TestReminderIntakeRequiresExplicitSchemaAndAuthenticatedKafka(t *testing.T) {
	env := map[string]string{"NOTIFICATION_ENABLE_FEATURES": "inbox,realtime"}
	getenv := func(key string) string { return env[key] }
	if err := validateReminderIntakeSelection(getenv, postgres.SchemaVersion); err != nil {
		t.Fatal("default-off intake rejected existing schema 4", err)
	}
	env["NOTIFICATION_ENABLE_REMINDER_INTAKE"] = "true"
	if err := validateReminderIntakeSelection(getenv, postgres.DeliverySchemaVersion); err == nil {
		t.Fatal("intake accepted unverified Kafka")
	}
	env["KAFKA_TLS_ENABLED"] = "true"
	if err := validateReminderIntakeSelection(getenv, postgres.SchemaVersion); err == nil {
		t.Fatal("intake accepted a schema without durable aliases")
	}
	if err := validateReminderIntakeSelection(getenv, postgres.DeliverySchemaVersion); err != nil {
		t.Fatal(err)
	}
}
