package main

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// Test only fail-closed startup before any network/storage access. Successful
// enabled composition is covered by the existing real SQL/TLS joint flow.
func TestMinimumRuntimeRejectsMissingCredentials(t *testing.T) {
	for _, key := range []string{"NOTIFICATION_TLS_CERT_FILE", "NOTIFICATION_TLS_KEY_FILE", "NOTIFICATION_GATEWAY_CA_FILE", "NOTIFICATION_TICKET_KEY_FILE", "NOTIFICATION_TICKET_KEY_ID", "NOTIFICATION_REDIS_URL"} {
		t.Setenv(key, "")
	}
	check := func() {
		t.Helper()
		app, cleanup, err := minimumRuntime(context.Background(), nil, 4)
		if cleanup != nil {
			defer cleanup()
		}
		if err == nil || app != nil {
			t.Fatal("incomplete runtime accepted")
		}
		if err.Error() != "minimum Notification runtime configuration is incomplete" {
			t.Fatal("raw configuration error escaped")
		}
	}
	check()
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	pair := server.TLS.Certificates[0]
	encodedKey, err := x509.MarshalPKCS8PrivateKey(pair.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, raw []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	t.Setenv("NOTIFICATION_TLS_CERT_FILE", write("cert.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: pair.Certificate[0]})))
	check() // missing key
	t.Setenv("NOTIFICATION_TLS_KEY_FILE", write("key.pem", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encodedKey})))
	check() // missing CA
	t.Setenv("NOTIFICATION_GATEWAY_CA_FILE", write("bad-ca.pem", []byte("not a trust root")))
	check()
	t.Setenv("NOTIFICATION_GATEWAY_CA_FILE", os.Getenv("NOTIFICATION_TLS_CERT_FILE"))
	check() // missing signing key
	t.Setenv("NOTIFICATION_TICKET_KEY_FILE", write("short-key", []byte("short")))
	check()
	t.Setenv("NOTIFICATION_TICKET_KEY_FILE", write("signing-key", make([]byte, 32)))
	check() // missing signing key identity
	t.Setenv("NOTIFICATION_TICKET_KEY_ID", "test-only")
	t.Setenv("NOTIFICATION_REDIS_URL", "http://invalid.test")
	check() // invalid Redis scheme must fail before dialing or serving
}

func TestModerationSelectionIsExplicitAndIndependent(t *testing.T) {
	for _, tc := range []struct {
		features, moderation, tls string
		valid                     bool
	}{
		{"", "", "", true}, {"", "false", "", true}, {"inbox,realtime", "", "", true},
		{"inbox,realtime", "true", "true", true}, {"inbox,realtime", "true", "", false}, {"", "true", "true", false},
		{"inbox,realtime", "1", "true", false}, {"inbox,realtime", "all", "true", false},
	} {
		err := validateModerationSelection(func(k string) string {
			switch k {
			case "NOTIFICATION_ENABLE_FEATURES":
				return tc.features
			case "NOTIFICATION_ENABLE_MODERATION":
				return tc.moderation
			case "KAFKA_TLS_ENABLED":
				return tc.tls
			default:
				t.Fatalf("selection read unrelated credential %s", k)
				return ""
			}
		})
		if (err == nil) != tc.valid {
			t.Fatalf("features=%q moderation=%q err=%v", tc.features, tc.moderation, err)
		}
	}
}
