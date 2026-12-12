package main

import (
	"crypto/tls"
	"testing"
)

func TestDigestSelection(t *testing.T) {
	for _, tc := range []struct {
		name, flag, features string
		valid                bool
	}{
		{"unset", "", "", true},
		{"explicitly_disabled", "false", "inbox,realtime", true},
		{"approved_feature_selection", "true", "inbox,realtime", true},
		{"foundation_mode", "true", "", false},
		{"incomplete_features", "true", "inbox", false},
		{"unknown_flag", "yes", "inbox,realtime", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := map[string]string{
				"NOTIFICATION_ENABLE_DIGEST":   tc.flag,
				"NOTIFICATION_ENABLE_FEATURES": tc.features,
			}
			if err := validateDigestSelection(func(key string) string { return env[key] }); (err == nil) != tc.valid {
				t.Fatalf("Digest selection validity = %v, want %v", err == nil, tc.valid)
			}
		})
	}
}

func TestDigestAuthorityTLSRejectsIncompleteProfile(t *testing.T) {
	for _, target := range []string{"", "auth.invalid", ":9000", "auth.invalid:0", "auth.invalid:9000"} {
		if _, err := privateAuthorityTLS(target, "", tls.Certificate{}); err == nil {
			t.Fatal("Digest authority accepted an incomplete profile")
		}
	}
}
