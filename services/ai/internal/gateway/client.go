// Package gateway reads learner-visible DSA content through the internal Envoy
// gateway, forwarding the learner's own credential so each owning service
// applies authentication, revocation and entitlement itself.
package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"go-judge-system/services/ai/internal/assistant"
)

const (
	requestTimeout = 5 * time.Second
	maxBody        = 4 << 20
)

var errNotFound = errors.New("gateway: not found")

type Client struct {
	base string
	http *http.Client
}

func New(baseURL string) *Client {
	return &Client{
		base: baseURL,
		http: &http.Client{
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
			Transport:     &http.Transport{MaxIdleConnsPerHost: 8, IdleConnTimeout: 30 * time.Second},
		},
	}
}

type envelope struct {
	Status string          `json:"status"`
	Data   json.RawMessage `json:"data"`
}

// get decodes the project success envelope's data field into out.
func (c *Client) get(ctx context.Context, cred assistant.Credential, path string, query url.Values, out any) error {
	target := c.base + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return assistant.ErrUnavailable
	}
	req.Header.Set(cred.Header, cred.Value)
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return assistant.ErrUnavailable
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return assistant.ErrUnauthorized
	case http.StatusNotFound:
		return errNotFound
	default:
		return assistant.ErrUnavailable
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil || len(raw) > maxBody {
		return assistant.ErrUnavailable
	}
	var env envelope
	if json.Unmarshal(raw, &env) != nil || env.Status != "success" || json.Unmarshal(env.Data, out) != nil {
		return assistant.ErrUnavailable
	}
	return nil
}
