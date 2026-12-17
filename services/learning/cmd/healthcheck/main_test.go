package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func healthAddr(server *httptest.Server) string {
	return strings.TrimPrefix(server.URL, "http://")
}

func TestReadinessStatusAndExitCode(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNoContent, http.StatusMovedPermanently, http.StatusServiceUnavailable} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			var requests atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != http.MethodGet || r.URL.RequestURI() != "/readyz" || r.Header.Get("Authorization") != "" {
					t.Error("probe did not use an unauthenticated GET /readyz")
				}
				w.WriteHeader(status)
			}))
			defer server.Close()
			code := run(healthAddr(server))
			if (code == 0) != (status == http.StatusOK) || requests.Load() != 1 {
				t.Fatalf("status %d: exit=%d requests=%d", status, code, requests.Load())
			}
		})
	}
}

func TestReadinessDoesNotFollowRedirects(t *testing.T) {
	var redirected atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirected.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/readyz", http.StatusFound)
	}))
	defer server.Close()
	if err := check(context.Background(), healthAddr(server)); err == nil {
		t.Fatal("redirect accepted as readiness")
	}
	if redirected.Load() != 0 {
		t.Fatal("probe contacted redirect target")
	}
}

func TestReadinessTwoSecondTimeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	defer server.Close()
	start := time.Now()
	if err := check(context.Background(), healthAddr(server)); err == nil {
		t.Fatal("blocked endpoint accepted as ready")
	}
	if elapsed := time.Since(start); elapsed > 4*time.Second {
		t.Fatalf("probe exceeded its two-second deadline: %s", elapsed)
	}
}

func TestReadinessHonorsCallerCancellation(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
	}))
	defer server.Close()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := check(ctx, healthAddr(server)); err == nil {
		t.Fatal("canceled probe accepted as ready")
	}
	if requests.Load() != 0 {
		t.Fatal("canceled probe reached endpoint")
	}
}

func TestReadinessTransportErrorIsSafe(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	addr := healthAddr(server)
	server.Close()
	err := check(context.Background(), addr)
	if err == nil || strings.Contains(err.Error(), addr) || strings.Contains(err.Error(), "http://") {
		t.Fatal("transport failure missing or exposes endpoint")
	}
}
