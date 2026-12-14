package main

import "testing"

func TestAdmissionRequiresExplicitProfile(t *testing.T) {
	env := map[string]string{"NOTIFICATION_ENABLE_INAPP_ADMISSION": "true", "NOTIFICATION_ENABLE_INAPP_REPORTS": "true", "NOTIFICATION_ENABLE_REMINDER_INTAKE": "true", "NOTIFICATION_SCHEMA_VERSION": "6", "NOTIFICATION_ADMISSION_DATABASE_URL": "writer", "NOTIFICATION_ADMISSION_CLOCK_FILE": "/run/clock", "NOTIFICATION_ENABLE_FEATURES": "inbox,realtime"}
	get := func(k string) string { return env[k] }
	if err := validateInAppReports(get, 6); err != nil {
		t.Fatal(err)
	}
	if validateInAppReports(get, 5) == nil {
		t.Fatal("accepted schema 5")
	}
	for key, value := range env {
		if key == "NOTIFICATION_ENABLE_INAPP_ADMISSION" {
			env[key] = "invalid"
		} else {
			delete(env, key)
		}
		if validateInAppReports(get, 6) == nil {
			t.Error("accepted missing or invalid", key)
		}
		env[key] = value
	}
}
