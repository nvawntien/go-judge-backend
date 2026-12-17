package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/metrics"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestContestRouterRecoversSanitizedPanicAndRecordsOneCompletion(t *testing.T) {
	gin.SetMode(gin.TestMode)
	core, entries := observer.New(zap.InfoLevel)
	registry := metrics.New("contest-service")
	router := NewRouterWithMetrics(Services{}, nil, nil, zap.New(core), registry)
	request := httptest.NewRequest(http.MethodGet, "/api/v1/contests", nil)
	request.Header.Set("X-Request-ID", "a0000000-0000-4000-8000-000000000099")
	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	envelope := decodeEnvelope(t, recorder)
	if envelope["status"] != "error" || envelope["code"] != float64(50000) || envelope["msg"] != "internal server error" {
		t.Fatalf("panic envelope=%v", envelope)
	}
	t.Logf("recorded panic response: status=%d code=%v msg=%q", recorder.Code, envelope["code"], envelope["msg"])
	if got := recorder.Body.String(); got == "" || containsAny(got, "nil pointer", "panic", "runtime error") {
		t.Fatalf("panic response is not sanitized: %q", got)
	}
	if len(entries.All()) != 1 {
		t.Fatalf("completion log count=%d", len(entries.All()))
	}
	fields := entries.All()[0].ContextMap()
	for key, want := range map[string]any{
		"event": "http.request.completed", "outcome": "panic", "http_status": int64(http.StatusInternalServerError),
		"http_route": "/api/v1/contests", "http_method": "GET", "correlation_id": "a0000000-0000-4000-8000-000000000099",
	} {
		if fields[key] != want {
			t.Errorf("log field %s=%v want=%v (all=%v)", key, fields[key], want, fields)
		}
	}

	families, err := registry.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, family := range families {
		if family.GetName() != "astra_http_requests_total" {
			continue
		}
		for _, metric := range family.GetMetric() {
			labels := map[string]string{}
			for _, label := range metric.GetLabel() {
				labels[label.GetName()] = label.GetValue()
			}
			if labels["route"] == "/api/v1/contests" && labels["method"] == "GET" && labels["status_class"] == "5xx" && labels["outcome"] == "panic" && metric.GetCounter().GetValue() == 1 {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("no single bounded route metric recorded for recovered panic")
	}
}

func containsAny(value string, needles ...string) bool {
	for _, needle := range needles {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}
