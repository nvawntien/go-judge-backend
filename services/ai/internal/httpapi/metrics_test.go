package httpapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-judge-system/services/ai/internal/assistant"
	"go-judge-system/services/ai/internal/httpapi"
	"go.uber.org/zap"
)

type metricsAsker struct{}

func (metricsAsker) Ask(context.Context, assistant.Credential, string) (assistant.Result, error) {
	return assistant.Result{Status: assistant.StatusFallback}, nil
}

func TestMetricsReportsAskOutcomes(t *testing.T) {
	router := httpapi.NewRouter(metricsAsker{}, &revocations{}, assistant.NewLimiter(httpapi.RateLimit, httpapi.RateWindow, time.Now), zap.NewNop())

	for _, authenticated := range []bool{true, false} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/assistant/ask", strings.NewReader(`{"question":"privacy-marker-question"}`))
		req.Header.Set("Content-Type", "application/json")
		want := http.StatusUnauthorized
		if authenticated {
			req.Header.Set("X-User-ID", "privacy-marker-user")
			req.Header.Set("X-Role", "user")
			req.Header.Set("X-Token-Iat", "1")
			req.Header.Set("Authorization", "Bearer privacy-marker-token")
			want = http.StatusOK
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("ask returned %d, want %d: %s", w.Code, want, w.Body)
		}
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("scrape returned %d", w.Code)
	}
	body := w.Body.String()
	for _, metric := range []string{
		`astra_ai_ask_requests_total{outcome="fallback"}`,
		`astra_ai_ask_requests_total{outcome="unauthorized"}`,
		`astra_ai_ask_duration_seconds_count{outcome="fallback"}`,
	} {
		if !strings.Contains(body, metric) {
			t.Errorf("missing %s", metric)
		}
	}
	if strings.Contains(body, "privacy-marker") {
		t.Fatal("scrape contains request identity or content")
	}
}
