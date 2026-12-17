package eval

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"go-judge-system/services/ai/internal/provider"
)

type billingResponse struct {
	body string
	calls int
}

func (res *billingResponse) RoundTrip(req *http.Request) (*http.Response, error) {
	res.calls++
	return &http.Response{
		StatusCode: http.StatusOK,
		Body: io.NopCloser(strings.NewReader(res.body)),
	}, nil
}

func TestMeterStopsWhenSpendCannotContinue(t *testing.T) {
	for _, tc := range []struct {
		name string
		billing string
		failure string
		unknown bool
		wantSpend float64
	}{
		{name: "missing cost", failure: "missing_cost", unknown: true},
		{name: "above reservation", billing: `,"usage":{"cost":0.004}`, failure: "reservation_exceeded", wantSpend: 0.004},
		{name: "insufficient remainder", billing: `,"usage":{"cost":0.002}`, failure: "budget_exhausted", wantSpend: 0.002},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, server, err := newMeter("fake", requestReserveUSD)
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			response := &billingResponse{body: `{"answers":{"policy":{"type":"choice","choice":"allow"}}`+tc.billing+`}`}
			m.client.Transport = response
			model := provider.NewClient(server.URL, m.localToken, embeddingModel, chatModel)
			_, _ = model.AllowsQuestion(t.Context(), "What is an algorithm?")
			_, err = model.AllowsQuestion(t.Context(), "What is an algorithm?")
			server.Close()
			if err == nil || response.calls != 1 || m.failure != tc.failure || m.unknownCost != tc.unknown || m.spend != tc.wantSpend {
				t.Fatalf("second call err=%v, calls=%d, failure=%s, unknown=%v, spend=%g", err, response.calls, m.failure, m.unknownCost, m.spend)
			}
		})
	}
}

func TestMeterAllowsLargeEmbeddingBatchesOnly(t *testing.T) {
	post := func(path, body string) string {
		m, server, err := newMeter("fake", 0.01)
		if err != nil {
			t.Fatal(err)
		}
		defer server.Close()
		m.client.Transport = &billingResponse{body: `{"data":[],"usage":{"cost":0.0001}}`}
		req, _ := http.NewRequest(http.MethodPost, server.URL+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+m.localToken)
		if res, err := http.DefaultClient.Do(req); err == nil {
			res.Body.Close()
		}
		return m.failure
	}
	big := strings.Repeat("x", 100<<10)
	if f := post("/embeddings", `{"model":"`+embeddingModel+`","input":["`+big+`"]}`); f != "" {
		t.Fatalf("a large embedding batch was rejected: %s", f)
	}
	if f := post("/chat/completions", `{"model":"`+chatModel+`","max_tokens":400,"messages":"`+big+`"}`); f != "unexpected_request" {
		t.Fatalf("an oversized chat request was relayed: %q", f)
	}
}
