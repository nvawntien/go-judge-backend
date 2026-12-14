package main

import (
	"testing"

	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
)

func TestEmailSelectionRequiresExplicitDeliverySchema(t *testing.T) {
	for _, trial := range []struct {
		flag, schema, features string
		valid                  bool
	}{
		{"", "", "", true},
		{"false", "5", "", true},
		{"true", "5", "inbox,realtime", true},
		{"true", "", "inbox,realtime", false},
		{"true", "4", "inbox,realtime", false},
		{"true", "5", "", false},
		{"true", "05", "inbox,realtime", false},
		{"true", "6", "inbox,realtime", true},
		{"true", "7", "inbox,realtime", false},
		{"TRUE", "5", "inbox,realtime", false},
	} {
		env := map[string]string{"NOTIFICATION_SCHEMA_VERSION": trial.schema, "NOTIFICATION_ENABLE_EMAIL": trial.flag, "NOTIFICATION_ENABLE_FEATURES": trial.features}
		version, err := postgres.ExpectedSchemaVersion(trial.schema)
		if err == nil {
			err = validateEmailSelection(func(key string) string { return env[key] }, version)
		}
		if (err == nil) != trial.valid {
			t.Errorf("%+v: unexpected selection result %v", trial, err)
		}
	}
}
