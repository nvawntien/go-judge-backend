package main

import (
	"context"
	"testing"
)

func TestInAppReportSelection(t *testing.T) {
	env := map[string]string{}
	get := func(key string) string { return env[key] }
	for _, tc := range []struct {
		flag, features, schema string
		version                int
		ok                     bool
	}{
		{"", "", "", 4, true}, {"false", "", "", 5, true}, {"TRUE", "inbox,realtime", "5", 5, false},
		{"true", "", "5", 5, false}, {"true", "inbox,realtime", "4", 4, false}, {"true", "inbox,realtime", "5", 4, false},
		{"true", "inbox,realtime", "5", 5, true},
	} {
		env["NOTIFICATION_ENABLE_INAPP_REPORTS"] = tc.flag
		env["NOTIFICATION_ENABLE_FEATURES"] = tc.features
		env["NOTIFICATION_SCHEMA_VERSION"] = tc.schema
		if (validateInAppReports(get, tc.version) == nil) != tc.ok {
			t.Fatalf("unexpected selection %+v", tc)
		}
	}
	if enableInAppReports(context.Background(), nil, nil, get) == nil {
		t.Fatal("missing identity")
	}
}
