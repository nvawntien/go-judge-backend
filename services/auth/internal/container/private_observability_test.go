package container

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"go-judge-system/pkg/config"
	sharedgrpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/metrics"
	"go.uber.org/zap"
	googlegrpc "google.golang.org/grpc"
)

// Exercise the root-to-interceptor-to-public-scrape path: a detached or nil
// private registry would make a successful private RPC disappear from metrics.
func TestPrivateRPCCompletionUsesProcessRegistry(t *testing.T) {
	registry := metrics.New("auth-service")
	configuredLogger := zap.NewNop()
	app := NewApp(&config.Config{}, nil, nil, configuredLogger, nil, registry)
	observe := sharedgrpc.UnaryServerObservability(app.Logger, "auth-service", app.Registry)
	_, err := observe(t.Context(), nil, &googlegrpc.UnaryServerInfo{FullMethod: "/auth.v1.ReviewAccountService/ObserveAccount"}, func(context.Context, any) (any, error) { return nil, nil })
	if err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	registry.Handler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if response.Code != http.StatusOK {
		t.Fatal("process metrics scrape failed")
	}
	found := false
	for _, line := range strings.Split(response.Body.String(), "\n") {
		if strings.HasPrefix(line, "astra_grpc_requests_total{") && strings.Contains(line, `grpc_code="OK"`) && strings.HasSuffix(line, " 1") {
			found = true
		}
	}
	if !found {
		t.Fatal("successful private RPC not visible in process metrics")
	}
}
