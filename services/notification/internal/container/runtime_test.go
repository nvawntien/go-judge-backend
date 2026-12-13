package container

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/testkit"
	"go.uber.org/zap"
)

func TestMinimumRuntimeRejectsMissingTrustBeforeStorageAccess(t *testing.T) {
	tickets, err := auth.NewTickets(make([]byte, 32), "astracode/notification-service", "test")
	if err != nil {
		t.Fatal(err)
	}
	secure := &tls.Config{MinVersion: tls.VersionTLS12, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: x509.NewCertPool(), Certificates: []tls.Certificate{{}}}
	for _, tc := range []struct {
		name        string
		transport   *tls.Config
		uri, origin string
	}{
		{"plaintext", nil, "spiffe://astracode/gateway", "https://example.test"},
		{"unverified-peer", &tls.Config{MinVersion: tls.VersionTLS12}, "spiffe://astracode/gateway", "https://example.test"},
		{"missing-identity", secure, "", "https://example.test"},
		{"insecure-origin", secure, "spiffe://astracode/gateway", "http://example.test"},
		{"wildcard-origin", secure, "spiffe://astracode/gateway", "*"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// A zero pool deliberately panics if the constructor reaches SQL before rejecting trust.
			if _, err := NewRuntime(context.Background(), ":8084", tc.uri, tc.origin, &pgxpool.Pool{}, postgres.SchemaVersion, new(testkit.Revocations), tickets, tc.transport, zap.NewNop(), nil); err == nil {
				t.Fatal("insecure runtime accepted")
			}
		})
	}
}

func TestRuntimeHealthMethodDoesNotFallThroughToBusinessRouter(t *testing.T) {
	pingCalls := 0
	business := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	})
	handler := runtimeHTTPHandler(business, func(context.Context) error {
		pingCalls++
		return nil
	})

	request := httptest.NewRequest(http.MethodPost, "/healthz", nil)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusMethodNotAllowed || response.Header().Get("Allow") != "GET, HEAD" || pingCalls != 0 {
		t.Fatalf("unsupported health method reached the wrong handler: status=%d allow=%q pingCalls=%d", response.Code, response.Header().Get("Allow"), pingCalls)
	}

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		response = httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(method, "/healthz", nil))
		if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s health probe changed: status=%d cache=%q", method, response.Code, response.Header().Get("Cache-Control"))
		}
	}
	if pingCalls != 2 {
		t.Fatalf("GET and HEAD each need one health check, got %d", pingCalls)
	}
}
