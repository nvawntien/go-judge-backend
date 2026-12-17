package eval

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"
)

const (
	openRouter = "https://openrouter.ai/api/v1"
	embeddingModel = "mongodb/voyage-4-lite"
	chatModel = "deepseek/deepseek-v4.1-flash-1214"
	decisionModel = "typesafe/jev-1.14"
	requestReserveUSD = 0.003
	maxBudgetUSD = 0.25
	maxRequestBytes = 24 << 10
	// An embedding batch carries up to 64 documents of 1,500 runes each.
	maxEmbeddingRequestBytes = 512 << 10
	maxResponseBytes = 16 << 20
)

type meter struct {
	mu sync.Mutex
	client *http.Client
	key string
	localToken string
	budget float64
	spend float64
	pending int
	calls int
	failure string
	unknownCost bool
}

func newMeter(key string, budget float64) (*meter, *httptest.Server, error) {
	if key == "" || !(budget >= requestReserveUSD && budget <= maxBudgetUSD) {
		return nil, nil, errors.New("live evaluation requires AI_API_KEY and a budget between $0.003 and $0.25")
	}
	m := &meter{
		key: key,
		localToken: rand.Text(),
		budget: budget,
		client: &http.Client{
			Timeout: 2 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
	return m, httptest.NewServer(m), nil
}

func (m *meter) admit() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failure != "" {
		return false
	}
	if m.spend + float64(m.pending+1)*requestReserveUSD > m.budget {
		m.failure = "budget_exhausted"
		return false
	}
	m.calls++
	m.pending++
	return true
}

func (m *meter) settle(cost *float64, succeeded bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pending--
	switch {
	case cost == nil:
		m.unknownCost = true
		m.failure = "missing_cost"
	default:
		m.spend += *cost
		if m.failure != "" {
			return
		}
		switch {
		case *cost > requestReserveUSD || m.spend > m.budget:
			m.failure = "reservation_exceeded"
		case !succeeded:
			m.failure = "provider_error"
		}
	}
}

func (m *meter) fail(reason string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.failure == "" {
		m.failure = reason
	}
}

func (m *meter) failed() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.failure != ""
}

func (m *meter) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if req.Header.Get("Authorization") != "Bearer "+m.localToken {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	limit := maxRequestBytes
	if req.URL.Path == "/embeddings" {
		limit = maxEmbeddingRequestBytes
	}
	payload, err := io.ReadAll(io.LimitReader(req.Body, int64(limit)+1))
	if err != nil || len(payload) > limit || !validRequest(req, payload) {
		m.fail("unexpected_request")
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !m.admit() {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	response, status := m.forward(req, payload)
	cost := responseCost(response)
	m.settle(cost, status == http.StatusOK)
	if status != http.StatusOK || m.failed() {
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(response)
}

func validRequest(req *http.Request, payload []byte) bool {
	if req.Method != http.MethodPost || req.URL.RawQuery != "" {
		return false
	}
	var body struct {
		Model string
		MaxTokens int `json:"max_tokens"`
	}
	if json.Unmarshal(payload, &body) != nil {
		return false
	}
	switch req.URL.Path {
	case "/decisions":
		return body.Model == decisionModel
	case "/embeddings":
		return body.Model == embeddingModel
	case "/chat/completions":
		return body.Model == chatModel && body.MaxTokens > 0 && body.MaxTokens <= 400
	}
	return false
}

func (m *meter) forward(local *http.Request, payload []byte) ([]byte, int) {
	req, err := http.NewRequestWithContext(local.Context(), http.MethodPost, openRouter+local.URL.Path, bytes.NewReader(payload))
	if err != nil {
		return nil, 0
	}
	req.Header.Set("Authorization", "Bearer "+m.key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	client := m.client
	if local.URL.Path != "/decisions" {
		longer := *client
		longer.Timeout = 9 * time.Second
		client = &longer
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, 0
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if err != nil || len(raw) > maxResponseBytes {
		return nil, 0
	}
	return raw, res.StatusCode
}

func responseCost(raw []byte) *float64 {
	var response struct {
		Usage struct {
			Cost *float64
		}
	}
	if json.Unmarshal(raw, &response) != nil {
		return nil
	}
	cost := response.Usage.Cost
	if cost == nil || *cost < 0 || math.IsNaN(*cost) || math.IsInf(*cost, 0) {
		return nil
	}
	return cost
}
