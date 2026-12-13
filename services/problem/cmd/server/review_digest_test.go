package main

import "testing"

func TestDigestPrivateListenerDefaultsOffAndRequiresCredentials(t *testing.T) {
	for _, tc := range []struct {
		name, flag string
		fail       bool
	}{
		{"disabled", "false", false},
		{"malformed", "invalid", true},
		{"missing server credentials", "true", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PROBLEM_DIGEST_ENABLED", tc.flag)
			t.Setenv("PROBLEM_DIGEST_TLS_CERT_FILE", "")
			t.Setenv("PROBLEM_DIGEST_TLS_KEY_FILE", "")
			server, err := (&problemServer{}).newDigestListener(t.Context())
			if server != nil || (err != nil) != tc.fail {
				t.Fatal("invalid listener selection")
			}
		})
	}
}
