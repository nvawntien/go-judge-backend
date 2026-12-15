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

func TestSocialInboxSelection(t *testing.T) {
	env := map[string]string{"NOTIFICATION_SCHEMA_VERSION": "7", "NOTIFICATION_ENABLE_FOLLOW": "true", "NOTIFICATION_ENABLE_MODERATION": "true", "NOTIFICATION_ENABLE_FEATURES": "inbox,realtime", "KAFKA_TLS_ENABLED": "true"}
	get := func(k string) string { return env[k] }
	if !validFollowSelection(get, postgres.SocialSchemaVersion) || validFollowSelection(get, postgres.AdmissionSchemaVersion) {
		t.Fatal("schema binding")
	}
	if !deliveryProfile(get, postgres.SocialSchemaVersion) {
		t.Fatal("report recovery not preserved")
	}
	for _, k := range []string{"NOTIFICATION_ENABLE_FOLLOW", "KAFKA_TLS_ENABLED", "NOTIFICATION_ENABLE_MODERATION", "NOTIFICATION_ENABLE_FEATURES"} {
		saved := env[k]
		delete(env, k)
		if validFollowSelection(get, postgres.SocialSchemaVersion) {
			t.Fatal(k)
		}
		env[k] = saved
	}
}
