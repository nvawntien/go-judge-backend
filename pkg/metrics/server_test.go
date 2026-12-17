package metrics

import (
	"context"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"go-judge-system/pkg/config"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestPrivateMetricsListenerHealthAndScrapeOutageIndependence(t *testing.T) {
	cfg := &config.Config{Server: config.ServerConfig{Port: 1}}
	registry := New("submission-service")
	server := NewServer(cfg, registry)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- server.Run(ctx) }()
	select {
	case <-server.Ready():
	case err := <-done:
		t.Fatal(err)
	case <-time.After(time.Second):
		t.Fatal("metrics bind failed")
	}
	_, port, err := net.SplitHostPort(server.Address())
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{Proxy: nil}, Timeout: time.Second}
	response, err := client.Get("http://127.0.0.1:" + port + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != 200 || !strings.Contains(string(data), "process_resident_memory_bytes") {
		t.Fatal("actual scrape unavailable")
	}
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// Closing scrape transport cannot stop independent operation accounting.
	registry.RegisterRoute("GET", "/health")
	request := registry.BeginHTTP()
	request.Finish("/health", "GET", 200, "success", "", time.Millisecond)
	if _, err := registry.Registry.Gather(); err != nil {
		t.Fatal(err)
	}
	if _, err := client.Get("http://127.0.0.1:" + port + "/metrics"); err == nil {
		t.Fatal("closed listener still serves")
	}
}

func TestApplicationHealthIsSeparateFromScrapeReachability(t *testing.T) {
	var healthy atomic.Bool
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !healthy.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer app.Close()
	parsed, err := url.Parse(app.URL)
	if err != nil {
		t.Fatal(err)
	}
	_, portText, err := net.SplitHostPort(parsed.Host)
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	registry := New("submission-service")
	server := NewServer(&config.Config{Server: config.ServerConfig{Port: port}}, registry)
	observer := NewObserver(registry, server.sources...)
	observer.Cycle(context.Background(), time.Second)
	if testutil.ToFloat64(registry.observationSuccess.WithLabelValues("application_health")) != 0 {
		t.Fatal("unhealthy app treated as ready")
	}
	response := httptest.NewRecorder()
	registry.Handler().ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	if response.Code != 200 {
		t.Fatal("app failure broke metrics scrape")
	}
	healthy.Store(true)
	observer.Cycle(context.Background(), time.Second)
	last := testutil.ToFloat64(registry.observationLast.WithLabelValues("application_health"))
	if testutil.ToFloat64(registry.observationSuccess.WithLabelValues("application_health")) != 1 || last == 0 {
		t.Fatal("actual health success absent")
	}
	app.Close()
	observer.Cycle(context.Background(), time.Second)
	if testutil.ToFloat64(registry.observationSuccess.WithLabelValues("application_health")) != 0 || testutil.ToFloat64(registry.observationLast.WithLabelValues("application_health")) != last {
		t.Fatal("failed health refreshed last success")
	}
}
