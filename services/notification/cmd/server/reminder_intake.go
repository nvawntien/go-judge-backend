package main

import (
	"errors"

	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
)

func validateReminderIntakeSelection(getenv func(string) string, version int) error {
	switch getenv("NOTIFICATION_ENABLE_REMINDER_INTAKE") {
	case "", "false":
		return nil
	case "true":
		if (version == postgres.DeliverySchemaVersion || version == postgres.AdmissionSchemaVersion || (version == postgres.SocialSchemaVersion || version == postgres.CommunitySchemaVersion)) && getenv("NOTIFICATION_ENABLE_FEATURES") == "inbox,realtime" && getenv("KAFKA_TLS_ENABLED") == "true" {
			return nil
		}
	}
	return errors.New("Notification Reminder intake requires Inbox/Realtime, Delivery schema and authenticated Kafka")
}
