package container

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func validProcessEnvironment() map[string]string {
	return map[string]string{
		"LEARNING_DATABASE_URL": "postgres://fixture:synthetic-secret@127.0.0.1/learning_db",
		"LEARNING_REDIS_URL":    "redis://127.0.0.1:6379/0", "LEARNING_LISTEN_ADDR": "127.0.0.1:9443",
		"LEARNING_HEALTH_ADDR": "127.0.0.1:9080", "LEARNING_GATEWAY_URI": "spiffe://astracode/gateway",
		"LEARNING_TLS_CERT_FILE": "/fixture/server.crt", "LEARNING_TLS_KEY_FILE": "/fixture/server.key",
		"LEARNING_CLIENT_CA_FILE": "/fixture/client-ca.crt", "LEARNING_SCHEMA_VERSION": "1",
	}
}
func TestProcessRequiresExplicitConfigurationAndAllocation(t *testing.T) {
	env := validProcessEnvironment()
	cfg, err := LoadProcessConfig(func(k string) string { return env[k] })
	if err != nil || cfg.Server.ExpectedSchemaVersion != 1 || cfg.Server.TLS != nil {
		t.Fatal("explicit configuration not retained")
	}
	for key := range env {
		t.Run(key, func(t *testing.T) {
			_, err := LoadProcessConfig(func(k string) string {
				if k == key {
					return ""
				}
				return env[k]
			})
			if err == nil || strings.Contains(err.Error(), "synthetic-secret") {
				t.Fatal("missing input accepted or secret disclosed")
			}
		})
	}
	for _, raw := range []string{"0", "-1", "01", " 1", "1.0", "", strings.Repeat("9", 30)} {
		_, err := LoadProcessConfig(func(k string) string {
			if k == "LEARNING_SCHEMA_VERSION" {
				return raw
			}
			return env[k]
		})
		if err == nil {
			t.Fatal("noncanonical/unallocated schema accepted")
		}
	}
	for _, addr := range []string{"127.0.0.1:0", "127.0.0.1:65536", "broken", ":abc"} {
		_, err := LoadProcessConfig(func(k string) string {
			if k == "LEARNING_LISTEN_ADDR" {
				return addr
			}
			return env[k]
		})
		if err == nil {
			t.Fatal("invalid business listener accepted")
		}
	}
}
func TestHealthProbeCannotLeaveLoopback(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:9080", "127.0.0.2:9080", "[::1]:9080"} {
		u, e := HealthURL(addr)
		if e != nil || !strings.HasSuffix(u, "/readyz") {
			t.Fatal("loopback probe rejected")
		}
	}
	for _, addr := range []string{"0.0.0.0:9080", "localhost:9080", "example.com:9080", "[::]:9080", "127.0.0.1:0", "127.0.0.1:65536", "user:pass@127.0.0.1:9080", "http://127.0.0.1:9080", "127.0.0.1:9080/path"} {
		if _, e := HealthURL(addr); e == nil {
			t.Fatalf("unsafe health destination accepted: %s", addr)
		}
	}
}
func TestLoopbackHealthIsBoundedAndHasNoBusinessRoutes(t *testing.T) {
	called := 0
	ready := func(ctx context.Context) error {
		called++
		d, ok := ctx.Deadline()
		if !ok || time.Until(d) > 2*time.Second {
			t.Error("readiness unbounded")
		}
		return nil
	}
	h := healthHandler(ready)
	for _, path := range []string{"/healthz", "/readyz"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("health status/cache incorrect")
		}
	}
	if called != 1 {
		t.Fatal("liveness unexpectedly depends on database")
	}
	for _, path := range []string{"/api/v1/learning/roadmaps", "/api/v1/me/learning/continue", "/api/v1/admin/learning/roadmaps"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Fatal("loopback listener exposed business API")
		}
	}
	h = healthHandler(func(context.Context) error { return errors.New("synthetic-secret") })
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil))
	if w.Code != 503 || strings.Contains(w.Body.String(), "synthetic-secret") {
		t.Fatal("unsafe readiness error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	w = httptest.NewRecorder()
	healthHandler(func(context.Context) error { return nil }).ServeHTTP(w, httptest.NewRequest("GET", "/readyz", nil).WithContext(ctx))
	if w.Code != 503 {
		t.Fatal("cancelled readiness accepted")
	}
}
func TestProcessDoesNotStartWithoutAnAllocation(t *testing.T) {
	if err := Run(context.Background(), ProcessConfig{}); err == nil {
		t.Fatal("unallocated process started")
	}
	if _, err := loadServerTLS(ProcessConfig{}); err == nil {
		t.Fatal("missing TLS files accepted")
	}
}

func TestDatabaseConfigurationCannotBlessAnotherDBOrUnverifiedRemote(t *testing.T) {
	for _, dsn := range []string{
		"postgres://fixture@127.0.0.1/learning_persistence_test?sslmode=disable",
		"postgres://fixture@127.0.0.1/auth_db?sslmode=disable",
		"postgres://fixture@postgres.astracode-app.svc/learning_db?sslmode=disable",
		"postgres://fixture@postgres.astracode-app.svc/learning_db?sslmode=require",
		"postgres://fixture@postgres.astracode-app.svc/learning_db?sslmode=prefer",
		"host=127.0.0.1,postgres.astracode-app.svc dbname=learning_db user=fixture sslmode=disable",
	} {
		if _, err := databaseConfig(dsn); err == nil {
			t.Fatal("unverified owning connection accepted")
		}
	}
	for _, dsn := range []string{
		"postgres://fixture@127.0.0.1/learning_db?sslmode=disable",
		"postgres://fixture@postgres.astracode-app.svc/learning_db?sslmode=verify-full",
	} {
		cfg, err := databaseConfig(dsn)
		if err != nil || cfg.ConnectTimeout > 2*time.Second {
			t.Fatal("valid bounded database configuration rejected")
		}
	}
}

func TestCreditProcessRequiresBothHistories(t *testing.T) {
	env := validProcessEnvironment()
	env["LEARNING_SCHEMA_VERSION"] = "2"
	env["LEARNING_GATEWAY_URI"] = "spiffe://astracode.local/gateway"
	fields := []string{"LEARNING_PRACTICE_TLS_DIR", "LEARNING_SUBMISSION_HISTORY", "LEARNING_QUIZ_HISTORY", "KAFKA_BROKERS"}
	for _, field := range fields {
		env[field] = "fixture"
	}
	if _, err := LoadProcessConfig(func(k string) string { return env[k] }); err != nil {
		t.Fatal(err)
	}
	for _, field := range fields {
		if _, err := LoadProcessConfig(func(k string) string {
			if k == field {
				return ""
			}
			return env[k]
		}); err == nil {
			t.Fatalf("accepted missing %s", field)
		}
	}
}

func TestManagedPracticeRequiresKafkaIdentity(t *testing.T) {
	env := validProcessEnvironment()
	env["LEARNING_SCHEMA_VERSION"] = "2"
	for _, key := range []string{"LEARNING_PRACTICE_TLS_DIR", "LEARNING_SUBMISSION_HISTORY", "LEARNING_QUIZ_HISTORY", "KAFKA_BROKERS"} {
		env[key] = "fixture"
	}
	read := func(k string) string { return env[k] }
	for _, flag := range []string{"", "false", "maybe", "true"} {
		env["KAFKA_TLS_ENABLED"] = flag
		if _, err := LoadProcessConfig(read); err == nil {
			t.Fatalf("managed transport without client identity accepted for %q", flag)
		}
	}
	env["LEARNING_GATEWAY_URI"] = "spiffe://astracode.local/gateway"
	env["KAFKA_TLS_ENABLED"] = "false"
	env["KAFKA_TLS_KEY_FILE"] = "partial"
	if _, err := LoadProcessConfig(read); err == nil {
		t.Fatal("silently ignored partial transport")
	}
}
