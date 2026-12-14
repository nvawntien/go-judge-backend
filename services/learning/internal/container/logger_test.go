package container

import (
	"context"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-judge-system/pkg/response"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestNewServerConfiguredLoggerCompletion(t *testing.T) {
	cert, pool := testCertificate(t)
	config := Config{
		Addr: "127.0.0.1:0", ExpectedSchemaVersion: 42,
		GatewayURI: "spiffe://astracode/gateway",
		TLS:        &tls.Config{Certificates: []tls.Certificate{cert}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert},
	}
	construct := func(t *testing.T, log *zap.Logger) *http.Server {
		t.Helper()
		db := sql.OpenDB(startupConnector{&startupProbe{database: "learning_db", version: 42}})
		t.Cleanup(func() { _ = db.Close() })
		cfg := config
		cfg.Logger = log
		server, err := NewServer(context.Background(), cfg, db, cutoffStore{})
		if err != nil {
			t.Fatal(err)
		}
		if server == nil || server.Handler == nil {
			t.Fatal("constructor returned no HTTP handler")
		}
		// Only startup schema probes are allowed. The rejection must succeed
		// with the database closed, before any application transaction/query.
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
		return server
	}

	t.Run("configured logger", func(t *testing.T) {
		core, entries := observer.New(zap.DebugLevel)
		log := zap.New(core).With(
			zap.String("service", "learning-service"),
			zap.String("environment", "test"),
			zap.String("version", "composition-regression"),
		)
		server := construct(t, log)
		const correlation = "12345678-1234-4234-8234-123456789abc"
		const sentinel = "PRIVATE_COMPOSITION_SENTINEL"
		req := httptest.NewRequest(http.MethodGet, "/api/v1/me/learning/roadmaps/private-roadmap?token="+sentinel, nil)
		req.Header.Set("X-Request-ID", correlation)
		req.Header.Set("Authorization", "Bearer "+sentinel)
		req.Header.Set("Cookie", "session="+sentinel)
		req.Header.Set("X-User-ID", sentinel)
		w := httptest.NewRecorder()
		server.Handler.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want 401", w.Code)
		}
		var body map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("invalid response JSON: %v", err)
		}
		if len(body) != 3 || body["status"] != "error" || body["code"] != float64(response.CodeUnauthorized) || body["msg"] != "verified gateway identity required" {
			t.Fatalf("unexpected rejection envelope: %v", body)
		}
		if !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") || strings.Contains(w.Body.String(), sentinel) {
			t.Fatal("rejection must be sanitized JSON")
		}
		if entries.Len() != 1 {
			t.Fatalf("configured logger captured %d entries, want one shared completion", entries.Len())
		}
		entry := entries.All()[0]
		if entry.Level != zap.InfoLevel || entry.Message != "HTTP request completed" {
			t.Fatalf("unexpected completion: %v %q", entry.Level, entry.Message)
		}
		fields := entry.ContextMap()
		for key, want := range map[string]any{
			"event": "http.request.completed", "service": "learning-service",
			"environment": "test", "version": "composition-regression",
			"correlation_id": correlation, "correlation_source": "gateway",
			"http_method": "GET", "http_route": "/api/v1/me/learning/roadmaps/:id",
			"http_status": int64(http.StatusUnauthorized), "app_code": int64(response.CodeUnauthorized),
			"outcome": "rejected", "error_type": "client", "response_bytes": int64(w.Body.Len()),
		} {
			if fields[key] != want {
				t.Errorf("%s = %v, want %v", key, fields[key], want)
			}
		}
		encoded, err := json.Marshal(fields)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(encoded), sentinel) || strings.Contains(string(encoded), "private-roadmap") {
			t.Fatal("completion exposed request secrets or raw resource path")
		}
	})

	t.Run("nil logger fallback", func(t *testing.T) {
		construct(t, nil)
	})
}
