package provider

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"go-judge-system/services/ai/internal/telemetry"
)

func TestProviderReportsJevVerdictsAndCost(t *testing.T) {
	cost := `astra_ai_provider_reported_cost_usd_total{operation="decisions"}`
	block := `astra_ai_jev_verdicts_total{stage="question",verdict="block"}`
	failed := `astra_ai_jev_verdicts_total{stage="grounding",verdict="error"}`
	requestError := `astra_ai_provider_requests_total{operation="decisions",outcome="error"}`
	beforeCost, beforeBlock := providerSample(t, cost), providerSample(t, block)
	beforeFailed, beforeRequestError := providerSample(t, failed), providerSample(t, requestError)

	client := chatServer(t, http.StatusOK, `{"answers":{"policy":{"type":"choice","choice":"block"}},"usage":{"cost":0.125}}`)
	if allowed, err := client.AllowsQuestion(context.Background(), "private-question"); err != nil || allowed {
		t.Fatalf("allowed=%t err=%v", allowed, err)
	}
	client = chatServer(t, http.StatusServiceUnavailable, `{"usage":{"cost":100}}`)
	if _, err := client.SupportsAnswer(context.Background(), "private-question", "private-excerpt", "private-draft"); err == nil {
		t.Fatal("expected provider error")
	}
	client = chatServer(t, http.StatusOK, `{"answers":{"policy":{"type":"choice","choice":"block"}},"usage":{"cost":"invalid"}}`)
	if allowed, err := client.AllowsQuestion(context.Background(), "private-question"); err != nil || allowed {
		t.Fatalf("invalid cost affected decision: allowed=%t err=%v", allowed, err)
	}

	for metric, want := range map[string]float64{
		cost: beforeCost + 0.125, block: beforeBlock + 2,
		failed: beforeFailed + 1, requestError: beforeRequestError + 1,
	} {
		if got := providerSample(t, metric); got != want {
			t.Errorf("%s = %g, want %g", metric, got, want)
		}
	}
}

func providerSample(t *testing.T, metric string) float64 {
	t.Helper()
	w := httptest.NewRecorder()
	telemetry.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("scrape returned %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "private-") {
		t.Fatal("scrape contains request content")
	}
	for line := range strings.Lines(w.Body.String()) {
		if value, found := strings.CutPrefix(line, metric+" "); found {
			n, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil {
				t.Fatal(err)
			}
			return n
		}
	}
	return 0
}
