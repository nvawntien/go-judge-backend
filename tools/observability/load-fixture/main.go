// Disposable workload generator. This calls the production logging/metric helpers;
// it does not replace the owning PostgreSQL/Kafka integration acceptance tests.
package main

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"
	"github.com/prometheus/common/expfmt"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/requestctx"
	"go.uber.org/zap"
)

func main() {
	if len(os.Args) >= 3 && strings.HasPrefix(os.Args[1], "network-probe") {
		started := time.Now()
		result := map[string]any{"kind": "execution_error", "reason": "transport", "status": 0}
		client := http.Client{Timeout: 3 * time.Second}
		if os.Args[1] == "network-probe-tls" {
			client.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
		}
		request, err := http.NewRequest(http.MethodGet, os.Args[2], nil)
		if err == nil && os.Args[1] == "network-probe-spoof" && len(os.Args) == 4 {
			for key, value := range map[string]string{"X-Forwarded-Tls-Client-Cert": os.Args[3], "X-Forwarded-Host": "grafana.testing.invalid", "X-Forwarded-Proto": "https", "X-Forwarded-Method": "GET", "X-Forwarded-Uri": "/login"} {
				request.Header.Set(key, value)
			}
		}
		var response *http.Response
		if err == nil {
			response, err = client.Do(request)
		}
		if err == nil {
			result["kind"] = "http"
			result["reason"] = "response"
			result["status"] = response.StatusCode
			response.Body.Close()
		} else {
			var network net.Error
			switch {
			case errors.As(err, &network) && network.Timeout():
				result["kind"] = "network_denial"
				result["reason"] = "timeout"
			case errors.Is(err, syscall.ECONNREFUSED):
				result["kind"] = "network_denial"
				result["reason"] = "refused"
			case errors.Is(err, syscall.ECONNRESET):
				result["kind"] = "network_denial"
				result["reason"] = "reset"
			case errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH):
				result["kind"] = "network_denial"
				result["reason"] = "unreachable"
			}
		}
		result["elapsed_ms"] = time.Since(started).Milliseconds()
		json.NewEncoder(os.Stdout).Encode(result)
		if result["kind"] == "execution_error" {
			os.Exit(2)
		}
		return
	}
	if len(os.Args) == 3 && strings.HasPrefix(os.Args[1], "probe") {
		client := http.Client{Timeout: 3 * time.Second}
		if os.Args[1] == "probe-tls" {
			// Reachability of the disposable API only; never an auth assertion.
			client.Transport = &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
		}
		resp, err := client.Get(os.Args[2])
		if err != nil {
			fmt.Println("denied or unreachable")
			os.Exit(1)
		}
		defer resp.Body.Close()
		io.Copy(io.Discard, resp.Body)
		fmt.Println(resp.StatusCode)
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "workload-control" {
		if err := controlWorkload(os.Stdin, os.Stdout, "http://127.0.0.1:8080/fixture"); err != nil {
			fmt.Fprintln(os.Stderr, "synthetic workload control failed")
			os.Exit(2)
		}
		return
	}
	if len(os.Args) >= 3 && os.Args[1] == "workload-probe" {
		expected := 0
		if len(os.Args) == 4 {
			var err error
			expected, err = strconv.Atoi(os.Args[3])
			if err != nil || expected < 0 || expected > maxFixtureSamples {
				json.NewEncoder(os.Stdout).Encode(map[string]any{"status": "BLOCKED", "mode": os.Args[2], "error_category": "invalid_probe_configuration"})
				os.Exit(2)
			}
		} else if len(os.Args) != 3 {
			json.NewEncoder(os.Stdout).Encode(map[string]any{"status": "BLOCKED", "mode": os.Args[2], "error_category": "invalid_probe_configuration"})
			os.Exit(2)
		}
		result := probeWorkload(&http.Client{Timeout: time.Second}, probeEndpoints{
			Health: "http://127.0.0.1:8080/health", Metrics: "http://127.0.0.1:9400/metrics",
		}, os.Args[2], expected)
		json.NewEncoder(os.Stdout).Encode(result)
		if result.Status != "PASS" {
			os.Exit(2)
		}
		return
	}

	service := os.Args[1]
	var sequence atomic.Int64
	var extraSamples atomic.Int64
	var failObservations atomic.Bool
	var burst atomic.Int64
	burst.Store(1)
	var gate sync.Mutex
	correlation := ""
	log := logger.NewLogger(config.LoggerConfig{Service: service, Environment: "s3", Version: "sha-76d83322aebe6cb6312653f9e96ccfcba6cc95a8"}, "release")
	registry := metrics.New(service)
	registry.RegisterRoute("POST", "/api/v1/submissions")
	registry.RegisterRoute("POST", "/api/v1/code/run")
	metricServer := &http.Server{Addr: ":9400", Handler: fixtureMetricsHandler(registry, &extraSamples)}
	defer metricServer.Close()
	go func() {
		if err := metricServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			panic(err)
		}
	}()
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	http.HandleFunc("/fixture", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			value, err := decodeWorkloadControl(r.Body)
			if err != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			gate.Lock()
			correlation = value.Correlation
			gate.Unlock()
			extraSamples.Store(value.Samples)
			failObservations.Store(value.FailObservations)
			if value.Burst > 0 && value.Burst <= 20 {
				burst.Store(value.Burst)
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"sequence": sequence.Load(), "samples": extraSamples.Load(), "burst": burst.Load(), "failed_observations": failObservations.Load(), "service": service})
	})
	healthServer := &http.Server{Addr: ":8080"}
	defer healthServer.Close()
	go func() {
		if err := healthServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			panic(err)
		}
	}()
	ctxStop, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctxStop.Done():
			_ = log.Sync()
			return
		case now := <-ticker.C:
			for emitted := int64(0); emitted < burst.Load(); emitted++ {
				id, attempt := uuid.NewString(), uuid.NewString()
				gate.Lock()
				if correlation != "" {
					id = correlation
				}
				gate.Unlock()
				ctx := requestctx.WithCorrelation(context.Background(), id, "propagated")
				request := registry.BeginHTTP()
				route := "/api/v1/submissions"
				if sequence.Load()%2 == 0 {
					route = "/api/v1/code/run"
				}
				rpc := registry.BeginRPC("/problem.ProblemService/GetProblemForJudging", "client", "problem-service")
				rpc("OK", "success")
				finish := registry.BeginJudge()
				finish("ACCEPTED")
				registry.PersistedVerdict("ACCEPTED")
				for _, source := range []string{"application_health", "outbox", "kafka_lag"} {
					var observationError error
					if failObservations.Load() {
						observationError = errors.New("synthetic observation failure")
					}
					registry.Observe(source, metrics.Sample{Group: "submission-service-v1", Topic: "judge.submission.results"}, observationError, now)
				}
				request.Finish(route, "POST", 201, "success", "", time.Millisecond)
				logger.FromContext(ctx, log).Info("Synthetic fixture verdict", zap.String("event", "submission.verdict.persisted"), zap.Int64("submission_id", sequence.Add(1)), zap.String("attempt_id", attempt), zap.String("verdict", "ACCEPTED"), zap.String("source_code", "M014_CENTRAL_SENSITIVE_SENTINEL"))
			}
		}
	}
}

// Only the fixture's management exec path uses this local control endpoint.
func controlWorkload(input io.Reader, output io.Writer, url string) error {
	body, err := io.ReadAll(io.LimitReader(input, 1025))
	if err != nil || len(body) > 1024 || !json.Valid(body) {
		return errors.New("invalid fixture control input")
	}
	request, err := http.NewRequest(http.MethodPut, url, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	client := http.Client{Timeout: time.Second}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return errors.New("fixture control refused")
	}
	result, err := io.ReadAll(io.LimitReader(response.Body, 4097))
	if err != nil || len(result) > 4096 || !json.Valid(result) {
		return errors.New("invalid fixture response")
	}
	_, err = output.Write(result)
	return err
}

const maxFixtureSamples = 3100

// Each bounded synthetic sample needs <128 bytes in text or protobuf, including
// metadata amortization; 512 KiB covers the fixed production families/runtime
// collectors. This is a fixture diagnostic bound, not a production scrape limit.
const maxProbeBody = maxFixtureSamples*128 + 512*1024

// Shared by the actual workload server and HTTP composition regressions.
func fixtureMetricsHandler(registry *metrics.Registry, count *atomic.Int64) http.Handler {
	registry.Registry.MustRegister(newFixtureSampleCollector(count))
	return registry.Handler()
}

type fixtureSampleCollector struct {
	count *atomic.Int64
	desc  *prometheus.Desc
}

func newFixtureSampleCollector(count *atomic.Int64) *fixtureSampleCollector {
	return &fixtureSampleCollector{count, prometheus.NewDesc("astra_fixture_sample", "Synthetic fixture samples for scrape-limit verification.", []string{"slot"}, nil)}
}
func (c *fixtureSampleCollector) Describe(ch chan<- *prometheus.Desc) { ch <- c.desc }
func (c *fixtureSampleCollector) Collect(ch chan<- prometheus.Metric) {
	count := c.count.Load()
	for i := int64(0); i < count; i++ {
		ch <- prometheus.MustNewConstMetric(c.desc, prometheus.GaugeValue, 1, strconv.FormatInt(i, 10))
	}
}

type workloadControl struct {
	Samples          int64
	Correlation      string
	Burst            int64
	FailObservations bool
}

func decodeWorkloadControl(input io.Reader) (workloadControl, error) {
	var value workloadControl
	body, err := io.ReadAll(io.LimitReader(input, 1025))
	if err != nil || len(body) > 1024 || json.Unmarshal(body, &value) != nil || value.Samples < 0 || value.Samples > maxFixtureSamples {
		return value, errors.New("invalid fixture control")
	}
	return value, nil
}

type endpointObservation struct {
	Endpoint           string `json:"endpoint"`
	HTTPStatus         int    `json:"http_status"`
	ContentType        string `json:"content_type,omitempty"`
	ContentEncoding    string `json:"content_encoding,omitempty"`
	AutoDecompressed   bool   `json:"auto_decompressed"`
	ErrorCategory      string `json:"error_category,omitempty"`
	ErrorMessage       string `json:"error_message,omitempty"`
	ElapsedMS          int64  `json:"elapsed_ms"`
	FixtureSampleCount int    `json:"fixture_sample_count"`
	UniqueSlots        int    `json:"unique_slots"`
	BodyBytes          int    `json:"body_bytes"`
	ObservedAt         string `json:"observed_at"`
	RequiredFamilies   bool   `json:"required_families"`
	IdentityVerified   bool   `json:"identity_verified"`
	ValidExposition    bool   `json:"valid_exposition"`
}
type workloadProbe struct {
	Status         string                `json:"status"`
	Mode           string                `json:"mode"`
	MetricsService string                `json:"metrics_service"`
	HealthStatus   int                   `json:"health_status"`
	MetricsStatus  int                   `json:"metrics_status"`
	Metrics        string                `json:"metrics,omitempty"`
	Endpoints      []endpointObservation `json:"endpoints"`
}
type probeEndpoints struct{ Health, Metrics string }
type probeClient interface {
	Do(*http.Request) (*http.Response, error)
}

func probeWorkload(client probeClient, endpoints probeEndpoints, mode string, expected int) workloadProbe {
	service := mode
	if service == "envoy" {
		service = "unknown"
	}
	result := workloadProbe{Status: "PASS", Mode: mode, MetricsService: service}
	// Fixed ordering, and a failure of one endpoint does not hide the other.
	for _, entry := range []struct{ name, url string }{{"health", endpoints.Health}, {"metrics", endpoints.Metrics}} {
		observation, body := probeEndpoint(client, entry.name, entry.url, service, expected)
		result.Endpoints = append(result.Endpoints, observation)
		if entry.name == "health" {
			result.HealthStatus = observation.HTTPStatus
		} else {
			result.MetricsStatus = observation.HTTPStatus
			if observation.ErrorCategory == "" {
				result.Metrics = string(body)
			}
		}
		if observation.ErrorCategory != "" {
			result.Status = "BLOCKED"
		}
	}
	return result
}
func probeEndpoint(client probeClient, name, url, service string, expected int) (observation endpointObservation, body []byte) {
	start := time.Now()
	observation.Endpoint = name
	observation.ObservedAt = start.UTC().Format(time.RFC3339Nano)
	defer func() { observation.ElapsedMS = time.Since(start).Milliseconds() }()
	fail := func(category string) {
		observation.ErrorCategory = category
		observation.ErrorMessage = "Fixture " + name + " observation failed: " + category
	}
	request, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		fail("request_construction")
		return
	}
	response, err := client.Do(request)
	if err != nil {
		fail(probeError(err, "transport"))
		return
	}
	defer response.Body.Close()
	observation.HTTPStatus = response.StatusCode
	observation.ContentType = response.Header.Get("Content-Type")
	observation.ContentEncoding = response.Header.Get("Content-Encoding")
	observation.AutoDecompressed = response.Uncompressed
	if response.StatusCode != http.StatusOK {
		fail("http_status")
		return
	}
	var reader io.Reader = response.Body
	if observation.ContentEncoding == "gzip" && !response.Uncompressed {
		compressed, e := gzip.NewReader(reader)
		if e != nil {
			fail(probeError(e, "compression"))
			return
		}
		defer compressed.Close()
		reader = compressed
	} else if observation.ContentEncoding != "" && observation.ContentEncoding != "identity" && !response.Uncompressed {
		fail("compression")
		return
	}
	body, err = io.ReadAll(io.LimitReader(reader, maxProbeBody+1))
	observation.BodyBytes = len(body)
	if err != nil {
		category := probeError(err, "body_read")
		if errors.Is(err, io.ErrUnexpectedEOF) && (response.Uncompressed || observation.ContentEncoding == "gzip") {
			category = "compression"
		}
		fail(category)
		return
	}
	if len(body) > maxProbeBody {
		fail("body_size")
		return
	}
	if name == "metrics" {
		category := validateExposition(body, response.Header, service, expected, &observation)
		if category != "" {
			fail(category)
		}
	}
	return
}
func probeError(err error, fallback string) string {
	var network net.Error
	if errors.As(err, &network) && network.Timeout() {
		return "timeout"
	}
	var corrupt flate.CorruptInputError
	if errors.Is(err, gzip.ErrHeader) || errors.Is(err, gzip.ErrChecksum) || errors.As(err, &corrupt) {
		return "compression"
	}
	return fallback
}
func validateExposition(body []byte, header http.Header, service string, expected int, observation *endpointObservation) string {
	format := expfmt.ResponseFormat(header)
	if format == expfmt.FmtUnknown {
		return "invalid_exposition"
	}
	decoder := expfmt.NewDecoder(bytes.NewReader(body), format)
	families := map[string]*dto.MetricFamily{}
	for {
		var family dto.MetricFamily
		err := decoder.Decode(&family)
		if err == io.EOF {
			break
		}
		if err != nil {
			return "invalid_exposition"
		}
		if _, duplicate := families[family.GetName()]; duplicate {
			return "invalid_exposition"
		}
		families[family.GetName()] = &family
	}
	for _, name := range []string{"go_goroutines", "astra_http_requests_total"} {
		family := families[name]
		if family == nil || len(family.Metric) == 0 {
			return "missing_metrics"
		}
	}
	for _, name := range []string{"go_goroutines", "astra_http_requests_total"} {
		family := families[name]
		for _, metric := range family.Metric {
			correct := false
			for _, label := range metric.Label {
				if label.GetName() == "service" {
					correct = label.GetValue() == service
				}
			}
			if !correct {
				return "service_identity"
			}
		}
	}
	observation.RequiredFamilies = true
	observation.IdentityVerified = true
	slots := map[string]bool{}
	if family := families["astra_fixture_sample"]; family != nil {
		for _, metric := range family.Metric {
			observation.FixtureSampleCount++
			if len(metric.Label) != 1 || metric.Label[0].GetName() != "slot" || metric.Gauge == nil || metric.Gauge.GetValue() != 1 {
				return "invalid_sample_labels"
			}
			slot := metric.Label[0].GetValue()
			index, err := strconv.Atoi(slot)
			if err != nil || index < 0 || index >= expected || strconv.Itoa(index) != slot || slots[slot] {
				return "invalid_sample_labels"
			}
			slots[slot] = true
		}
	}
	observation.UniqueSlots = len(slots)
	if observation.FixtureSampleCount != expected {
		return "sample_count"
	}
	observation.ValidExposition = true
	return ""
}
