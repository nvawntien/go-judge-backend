// Healthcheck probes the local /health endpoint for the scratch image.
package main

import (
	"context"
	"net"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := os.Getenv("AI_LISTEN_ADDR")
	if addr == "" {
		addr = ":8087"
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort("127.0.0.1", port)+"/health", nil)
	if err != nil {
		os.Exit(1)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		os.Exit(1)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		os.Exit(1)
	}
}
