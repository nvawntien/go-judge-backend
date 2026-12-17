package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go-judge-system/pkg/metrics"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestControlWorkload(t *testing.T) {
	for _, status := range []int{200, 400, 500} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "PUT" || r.Header.Get("Content-Type") != "application/json" {
				t.Error("control contract")
			}
			w.WriteHeader(status)
			w.Write([]byte(`{"samples":0,"burst":1}`))
		}))
		var result bytes.Buffer
		err := controlWorkload(strings.NewReader(`{"Samples":0,"Burst":1}`), &result, server.URL)
		server.Close()
		if (err == nil) != (status == 200) {
			t.Fatalf("status %d: %v", status, err)
		}
		if status != 200 && result.Len() != 0 {
			t.Fatal("refused response accepted")
		}
	}
	for _, body := range []string{"broken", strings.Repeat("x", 1025)} {
		if controlWorkload(strings.NewReader(body), &bytes.Buffer{}, "http://127.0.0.1:1") == nil {
			t.Fatal("invalid input accepted")
		}
	}
}

// Tests compose the production serializer, fixture collector and real HTTP
// client/probe; boundary-only collector doubles cannot establish wire validity.
func fixtureRegistry(count *atomic.Int64) *metrics.Registry {
	r := metrics.New("auth-service")
	r.RegisterRoute("POST", "/api/v1/submissions")
	r.BeginHTTP().Finish("/api/v1/submissions", "POST", 201, "success", "", time.Millisecond)
	return r
}

type headerClient struct {
	client           *http.Client
	encoding, accept string
}

func (c headerClient) Do(r *http.Request) (*http.Response, error) {
	if c.encoding != "" {
		r.Header.Set("Accept-Encoding", c.encoding)
	}
	if c.accept != "" {
		r.Header.Set("Accept", c.accept)
	}
	return c.client.Do(r)
}
func TestMetricsWireTransitions(t *testing.T) {
	for _, format := range []string{"", "text/plain; version=0.0.4", "application/vnd.google.protobuf; proto=io.prometheus.client.MetricFamily; encoding=delimited", "application/openmetrics-text; version=1.0.0"} {
		for _, encoding := range []string{"", "gzip", "identity"} {
			t.Run(format+"/"+encoding, func(t *testing.T) {
				var count atomic.Int64
				registry := fixtureRegistry(&count)
				server := httptest.NewServer(fixtureMetricsHandler(registry, &count))
				defer server.Close()
				health := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
				defer health.Close()
				client := headerClient{server.Client(), encoding, format}
				for _, n := range []int{0, 3100, 0} {
					count.Store(int64(n))
					result := probeWorkload(client, probeEndpoints{health.URL, server.URL}, "auth-service", n)
					if result.Status != "PASS" {
						t.Fatalf("samples %d: %+v", n, result.Endpoints)
					}
					metric := result.Endpoints[1]
					if metric.FixtureSampleCount != n || metric.UniqueSlots != n || !metric.ValidExposition || !metric.RequiredFamilies || !metric.IdentityVerified || metric.BodyBytes >= maxProbeBody {
						t.Fatalf("incomplete observation: %+v", metric)
					}
					if encoding == "" && !metric.AutoDecompressed {
						t.Fatal("default client did not exercise automatic gzip decoding")
					}
					if encoding == "gzip" && metric.ContentEncoding != "gzip" {
						t.Fatal("explicit gzip not exercised")
					}
					t.Logf("count=%d unique=%d decoded_bytes=%d content_type=%s auto_decompressed=%t", n, metric.UniqueSlots, metric.BodyBytes, metric.ContentType, metric.AutoDecompressed)
				}
			})
		}
	}
}
func TestPreviousAppendAfterHandlerFailsActualProbe(t *testing.T) {
	var count atomic.Int64
	registry := fixtureRegistry(&count)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		registry.Handler().ServeHTTP(w, r)
		for i := 0; i < 3100; i++ {
			fmt.Fprintf(w, "astra_fixture_sample{slot=\"%d\"} 1\n", i)
		}
	}))
	defer server.Close()
	result := probeWorkload(server.Client(), probeEndpoints{server.URL, server.URL}, "auth-service", 3100)
	if result.Status != "BLOCKED" || result.Endpoints[1].ErrorCategory != "compression" {
		t.Fatalf("old defect accepted: %+v", result.Endpoints)
	}
	t.Log("old append-after-handler rejected: HTTP", result.MetricsStatus, result.Endpoints[1].ErrorCategory)
}
func TestConcurrentCollectionAndControl(t *testing.T) {
	var count atomic.Int64
	registry := fixtureRegistry(&count)
	server := httptest.NewServer(fixtureMetricsHandler(registry, &count))
	defer server.Close()
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			count.Store(int64(i%2) * 3100)
		}
	}()
	for i := 0; i < 10; i++ {
		response, err := server.Client().Get(server.URL)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		var observation endpointObservation
		category := validateExposition(body, response.Header, "auth-service", 3100, &observation)
		if category == "sample_count" {
			observation = endpointObservation{}
			category = validateExposition(body, response.Header, "auth-service", 0, &observation)
		}
		if category != "" {
			t.Fatalf("non-atomic collection: %s", category)
		}
	}
	wg.Wait()
}

type clientFunc func(*http.Request) (*http.Response, error)

func (f clientFunc) Do(r *http.Request) (*http.Response, error) { return f(r) }
func TestProbeFailuresRemainStructuredAndIndependent(t *testing.T) {
	var count atomic.Int64
	registry := fixtureRegistry(&count)
	good := httptest.NewServer(fixtureMetricsHandler(registry, &count))
	defer good.Close()
	response, err := good.Client().Get(good.URL)
	if err != nil {
		t.Fatal(err)
	}
	valid, err := io.ReadAll(response.Body)
	response.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, category, body string
		status               int
	}{
		{"status", "http_status", "SENSITIVE_SENTINEL", 500},
		{"gzip", "compression", "invalid compressed SENSITIVE_SENTINEL", 200},
		{"parse", "invalid_exposition", "not {valid SENSITIVE_SENTINEL", 200},
		{"identity", "service_identity", strings.ReplaceAll(string(valid), "auth-service", "wrong-service"), 200},
		{"missing", "missing_metrics", "go_goroutines 1\n", 200},
		{"count", "sample_count", string(valid), 200},
		{"duplicate", "invalid_sample_labels", string(valid) + "astra_fixture_sample{slot=\"0\"} 1\nastra_fixture_sample{slot=\"0\"} 1\n", 200},
		{"size", "body_size", strings.Repeat("x", maxProbeBody+1), 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/plain; version=0.0.4")
				if tc.name == "gzip" {
					w.Header().Set("Content-Encoding", "gzip")
				}
				w.WriteHeader(tc.status)
				io.WriteString(w, tc.body)
			}))
			defer bad.Close()
			expected := 0
			if tc.name == "count" {
				expected = 3100
			}
			if tc.name == "duplicate" {
				expected = 1
			}
			result := probeWorkload(bad.Client(), probeEndpoints{bad.URL, bad.URL}, "auth-service", expected)
			if len(result.Endpoints) != 2 || result.Status != "BLOCKED" || result.Endpoints[1].ErrorCategory != tc.category {
				t.Fatalf("%+v", result.Endpoints)
			}
			encoded, _ := json.Marshal(result)
			if strings.Contains(string(encoded), "SENSITIVE_SENTINEL") {
				t.Fatal("unsafe failure payload")
			}
		})
	}
	for _, tc := range []struct {
		category, url string
		client        probeClient
	}{
		{"request_construction", "://bad", good.Client()},
		{"transport", "http://fixed", clientFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("SENSITIVE_SENTINEL") })},
		{"timeout", "http://fixed", clientFunc(func(*http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded })},
		{"body_read", "http://fixed", clientFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(errorReader{})}, nil
		})},
	} {
		result := probeWorkload(tc.client, probeEndpoints{tc.url, tc.url}, "auth-service", 0)
		if result.Status != "BLOCKED" || len(result.Endpoints) != 2 || result.Endpoints[1].ErrorCategory != tc.category {
			t.Fatalf("%s: %+v", tc.category, result.Endpoints)
		}
	}
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, errors.New("SENSITIVE_SENTINEL") }
func TestConfiguredSampleValidation(t *testing.T) {
	for _, n := range []int{-1, 0, 3100, 3101} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, err := decodeWorkloadControl(r.Body)
			if err != nil {
				w.WriteHeader(400)
				return
			}
			io.WriteString(w, `{"samples":0}`)
		}))
		err := controlWorkload(strings.NewReader(fmt.Sprintf(`{"Samples":%d}`, n)), &bytes.Buffer{}, server.URL)
		server.Close()
		if (err == nil) != (n >= 0 && n <= 3100) {
			t.Fatalf("sample count %d: %v", n, err)
		}
	}
}

func TestRealHTTPTimeoutAndEndpointIndependence(t *testing.T) {
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(30 * time.Millisecond); w.WriteHeader(200) }))
	defer slow.Close()
	result := probeWorkload(&http.Client{Timeout: 5 * time.Millisecond}, probeEndpoints{slow.URL, slow.URL}, "auth-service", 0)
	if len(result.Endpoints) != 2 || result.Endpoints[0].ErrorCategory != "timeout" || result.Endpoints[1].ErrorCategory != "timeout" {
		t.Fatalf("%+v", result.Endpoints)
	}
	var count atomic.Int64
	good := httptest.NewServer(fixtureMetricsHandler(fixtureRegistry(&count), &count))
	defer good.Close()
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer bad.Close()
	result = probeWorkload(good.Client(), probeEndpoints{bad.URL, good.URL}, "auth-service", 0)
	if result.Status != "BLOCKED" || result.HealthStatus != 503 || result.MetricsStatus != 200 || !result.Endpoints[1].ValidExposition {
		t.Fatalf("independent endpoint observations lost: %+v", result.Endpoints)
	}
}
