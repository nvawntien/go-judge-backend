// Healthcheck probes the separate loopback readiness listener.
package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"

	"go-judge-system/services/learning/internal/container"
)

func check(ctx context.Context, addr string) error {
	url, err := container.HealthURL(addr)
	if err != nil {
		return errors.New("invalid health address")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return errors.New("invalid health request")
	}
	// The validated literal loopback endpoint must be contacted directly, without
	// environment proxies or redirects to any other listener.
	transport := &http.Transport{DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{
		Transport: transport,
		Timeout:   2 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("health probe failed")
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("health unavailable")
	}
	return nil
}

func run(addr string) int {
	if check(context.Background(), addr) != nil {
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(os.Getenv("LEARNING_HEALTH_ADDR")))
}
