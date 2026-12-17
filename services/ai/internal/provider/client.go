// Package provider talks to the configured embeddings, chat and decisions API.
package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"time"

	"go-judge-system/services/ai/internal/telemetry"
)

const (
	embedBatch        = 64
	embedTimeout      = 10 * time.Second
	maxEmbedResponse  = 16 << 20
	errPrefix         = "provider: "
	maxEmbeddingDimen = 8192
)

// Client sends requests with a bearer key and never follows redirects, so the
// key cannot leave the configured base URL. Errors never carry response bodies,
// which may echo prompt content.
type Client struct {
	baseURL        string
	apiKey         string
	embeddingModel string
	chatModel      string
	http           *http.Client
}

func NewClient(baseURL, apiKey, embeddingModel, chatModel string) *Client {
	return &Client{
		baseURL: baseURL, apiKey: apiKey, embeddingModel: embeddingModel, chatModel: chatModel,
		http: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Transport:     &http.Transport{Proxy: http.ProxyFromEnvironment, MaxIdleConnsPerHost: 4, IdleConnTimeout: 30 * time.Second},
		},
	}
}

func (c *Client) post(ctx context.Context, path string, timeout time.Duration, limit int64, body, out any) (err error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	start := time.Now()
	var usage struct {
		Usage struct {
			Cost *float64 `json:"cost"`
		} `json:"usage"`
	}
	defer func() {
		telemetry.Provider(providerOperation(path), err, time.Since(start), usage.Usage.Cost)
	}()
	res, err := c.http.Do(req)
	if err != nil {
		return errors.New(errPrefix + "request failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 4096))
		return fmt.Errorf("%sstatus %d", errPrefix, res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(raw)) > limit {
		return errors.New(errPrefix + "unreadable response")
	}
	if json.Unmarshal(raw, &usage) != nil {
		usage.Usage.Cost = nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return errors.New(errPrefix + "malformed response")
	}
	return nil
}

func providerOperation(path string) string {
	switch path {
	case "/embeddings":
		return "embeddings"
	case "/chat/completions":
		return "chat"
	case "/decisions":
		return "decisions"
	default:
		return ""
	}
}

// embed returns one vector per input, in order, validated for shape.
func (c *Client) embed(ctx context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += embedBatch {
		batch := texts[start:min(start+embedBatch, len(texts))]
		var res struct {
			Data []struct {
				Index     int       `json:"index"`
				Embedding []float32 `json:"embedding"`
			} `json:"data"`
		}
		body := map[string]any{"model": c.embeddingModel, "input": batch, "encoding_format": "float"}
		if err := c.post(ctx, "/embeddings", embedTimeout, maxEmbedResponse, body, &res); err != nil {
			return nil, err
		}
		if len(res.Data) != len(batch) {
			return nil, errors.New(errPrefix + "embedding count mismatch")
		}
		ordered := make([][]float32, len(batch))
		for _, d := range res.Data {
			if d.Index < 0 || d.Index >= len(batch) || ordered[d.Index] != nil || !validVector(d.Embedding) {
				return nil, errors.New(errPrefix + "invalid embedding")
			}
			ordered[d.Index] = d.Embedding
		}
		out = append(out, ordered...)
	}
	return out, nil
}

func validVector(v []float32) bool {
	if len(v) == 0 || len(v) > maxEmbeddingDimen {
		return false
	}
	for _, x := range v {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return false
		}
	}
	return true
}
