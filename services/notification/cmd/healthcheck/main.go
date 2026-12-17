// Healthcheck verifies the Notification schema and private HTTP health endpoint.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"time"

	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
)

func check(ctx context.Context, client *http.Client, url string, schema func(context.Context) error) error {
	if err := schema(ctx); err != nil {
		return err
	}
	requestCtx := ctx
	var cancel context.CancelFunc = func() {}
	if client.Timeout > 0 {
		requestCtx, cancel = context.WithTimeout(ctx, client.Timeout)
	}
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return errors.New("Foundation health unavailable")
	}
	return requestCtx.Err()
}
func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	client, healthURL, err := probeConfiguration(os.Args[1:], os.Getenv)
	if err != nil {
		os.Exit(1)
	}
	defer client.CloseIdleConnections()
	version, err := postgres.ExpectedSchemaVersion(os.Getenv("NOTIFICATION_SCHEMA_VERSION"))
	if err != nil {
		os.Exit(1)
	}
	schema := func(ctx context.Context) error {
		if os.Getenv("NOTIFICATION_DATABASE_URL") == "" {
			return errors.New("disabled configuration required")
		}
		pool, err := postgres.OpenRuntime(ctx, os.Getenv("NOTIFICATION_DATABASE_URL"), version)
		if err == nil {
			pool.Close()
		}
		return err
	}
	if check(ctx, client, healthURL, schema) != nil {
		os.Exit(1)
	}
	if len(os.Args) > 1 {
		if len(os.Args) != 2 || os.Args[1] != "--snapshot" {
			os.Exit(1)
		}
		pool, err := postgres.OpenRuntime(ctx, os.Getenv("NOTIFICATION_DATABASE_URL"), version)
		if err != nil {
			os.Exit(1)
		}
		defer pool.Close()
		result, err := snapshot(ctx, pool, version)
		if err != nil {
			os.Exit(1)
		}
		if json.NewEncoder(os.Stdout).Encode(result) != nil {
			os.Exit(1)
		}
	}
}
