package http

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/response"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestRouterConfiguredLoggerCompletion(t *testing.T) {
	const sentinel = "SENSITIVE_SENTINEL"
	const correlation = "12345678-1234-4234-8234-123456789abc"
	for _, tc := range []struct {
		name    string
		reject  bool
		panic   bool
		status  int
		code    int
		outcome string
		level   zap.AtomicLevel
	}{
		{name: "success", status: 200, code: response.CodeRetrieved, outcome: "success", level: zap.NewAtomicLevelAt(zap.InfoLevel)},
		{name: "rejected claims", reject: true, status: 401, code: response.CodeUnauthorized, outcome: "rejected", level: zap.NewAtomicLevelAt(zap.InfoLevel)},
		{name: "panic", panic: true, status: 500, code: response.CodeInternalServer, outcome: "panic", level: zap.NewAtomicLevelAt(zap.ErrorLevel)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, store := fixture()
			if tc.panic {
				store.inspect = func(context.Context) { panic(sentinel) }
			}
			private := verified(user("learner"))
			if tc.reject {
				// Forgetting to authenticate must still fail closed in RequireClaims.
				private = func(c *gin.Context) { c.Next() }
			}
			core, entries := observer.New(zap.DebugLevel)
			log := zap.New(core).With(zap.String("service", "learning-service"), zap.String("environment", "test"), zap.String("version", "test-revision"))
			r := NewRouterWithLogger(svc, private, log)
			req := httptest.NewRequest("GET", "/api/v1/me/learning/roadmaps/dsa?token="+sentinel, nil)
			req.Header.Set("X-Request-ID", correlation)
			req.Header.Set("Authorization", sentinel)
			req.Header.Set("Cookie", "session="+sentinel)
			req.Header.Set("X-User-ID", sentinel)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			status(t, w, tc.status)
			if !json.Valid(w.Body.Bytes()) || strings.Contains(w.Body.String(), sentinel) {
				t.Fatalf("unsafe response JSON: %s", w.Body)
			}
			if entries.Len() != 1 {
				t.Fatalf("want exactly one shared completion entry, got %d", entries.Len())
			}
			entry := entries.All()[0]
			fields := entry.ContextMap()
			for key, want := range map[string]any{
				"event": "http.request.completed", "service": "learning-service", "environment": "test", "version": "test-revision",
				"correlation_id": correlation, "correlation_source": "gateway", "http_method": "GET",
				"http_route": "/api/v1/me/learning/roadmaps/:id", "http_status": int64(tc.status),
				"app_code": int64(tc.code), "outcome": tc.outcome, "response_bytes": int64(w.Body.Len()),
			} {
				if fields[key] != want {
					t.Errorf("%s = %v, want %v", key, fields[key], want)
				}
			}
			if entry.Level != tc.level.Level() {
				t.Errorf("level = %v, want %v", entry.Level, tc.level.Level())
			}
			if tc.panic && fields["error_code"] != "panic" {
				t.Error("panic completion missing panic classification")
			}
			fields["message"] = entry.Message
			raw, err := json.Marshal(fields)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(raw), sentinel) {
				t.Fatalf("sensitive data in completion JSON: %s", raw)
			}
			if tc.reject && store.calls != 0 {
				t.Fatal("rejected claims reached the application transaction")
			}
		})
	}
}

func TestRouterThirteenContractRoutes(t *testing.T) {
	// Exact method/path set from add-learning-roadmaps/contracts/learning.openapi.yaml,
	// with OpenAPI path parameters expressed in Gin syntax.
	want := []string{
		"GET /api/v1/learning/roadmaps",
		"GET /api/v1/learning/roadmaps/:id",
		"GET /api/v1/learning/roadmaps/:id/nodes/:node",
		"GET /api/v1/me/learning/roadmaps",
		"GET /api/v1/me/learning/roadmaps/:id",
		"GET /api/v1/me/learning/roadmaps/:id/nodes/:node",
		"GET /api/v1/me/learning/continue",
		"PUT /api/v1/me/learning/roadmaps/:id/follow",
		"POST /api/v1/me/learning/roadmaps/:id/nodes/:node/reading",
		"GET /api/v1/admin/learning/templates",
		"POST /api/v1/admin/learning/roadmaps",
		"GET /api/v1/admin/learning/roadmaps/:id",
		"PUT /api/v1/admin/learning/roadmaps/:id",
	}
	svc, _ := fixture()
	r := NewRouterWithLogger(svc, verified(user("learner")), zap.NewNop())
	var got []string
	for _, route := range r.Routes() {
		got = append(got, route.Method+" "+route.Path)
	}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("route contract mismatch:\n got %v\nwant %v", got, want)
	}
}

// Distinct IDs and unknown paths must not create unbounded metric route labels.
func TestRouterMetricsUsesRegisteredRouteLabels(t *testing.T) {
	svc, _ := fixture()
	registry := metrics.New("learning-service")
	r := NewRouterWithMetrics(svc, verified(user("learner")), zap.NewNop(), registry)
	for _, path := range []string{
		"/api/v1/learning/roadmaps/missing-one?token=PRIVATE_QUERY",
		"/api/v1/learning/roadmaps/missing-two",
		"/api/v1/learning/roadmaps/missing-three",
		"/unknown-one", "/unknown-two",
	} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Fatalf("status = %d, want 404", w.Code)
		}
	}
	families, err := registry.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]float64{}
	for _, family := range families {
		if family.GetName() != "astra_http_requests_total" {
			continue
		}
		for _, metric := range family.Metric {
			var route string
			for _, label := range metric.Label {
				if label.GetName() == "route" {
					route = label.GetValue()
				}
				if strings.Contains(label.GetValue(), "missing-") || strings.Contains(label.GetValue(), "unknown-") || strings.Contains(label.GetValue(), "PRIVATE_QUERY") {
					t.Fatalf("raw request data in metric label: %v", label)
				}
			}
			counts[route] += metric.Counter.GetValue()
		}
	}
	want := map[string]float64{"/api/v1/learning/roadmaps/:id": 3, "unmatched": 2}
	if !reflect.DeepEqual(counts, want) {
		t.Fatalf("route labels/counts = %v, want %v", counts, want)
	}
}
