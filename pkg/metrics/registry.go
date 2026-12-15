// Package metrics owns explicit per-process Prometheus registries. Labels are
// application-controlled and independent of diagnostic or authenticated identity.
package metrics

import (
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go-judge-system/pkg/config"
)

var transportBuckets = []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10}
var judgeBuckets = []float64{.1, .5, 1, 2.5, 5, 10, 30, 60, 120}

type Registry struct {
	Registry                                  *prometheus.Registry
	Service                                   string
	mu                                        sync.RWMutex
	routes                                    map[string]bool
	httpRequests                              *prometheus.CounterVec
	httpDuration                              *prometheus.HistogramVec
	httpFlight                                prometheus.Gauge
	rpcRequests                               *prometheus.CounterVec
	rpcDuration                               *prometheus.HistogramVec
	rpcFlight                                 *prometheus.GaugeVec
	sseFlight                                 prometheus.Gauge
	sseDuration                               *prometheus.HistogramVec
	judgeExecutions                           *prometheus.CounterVec
	judgeDuration                             prometheus.Observer
	judgeFlight                               prometheus.Gauge
	verdicts                                  *prometheus.CounterVec
	failures                                  *prometheus.CounterVec
	outboxPending, outboxAge, outboxExhausted *prometheus.GaugeVec
	lag                                       *prometheus.GaugeVec
	observationSuccess, observationLast       *prometheus.GaugeVec
}

func Provide(cfg config.LoggerConfig) *Registry { return New(cfg.Service) }
func New(service string) *Registry {
	switch service {
	case "auth-service", "problem-service", "submission-service", "judge-worker",
		"notification-service", "learning-service", "contest-service", "ai-service":
	default:
		service = "unknown"
	}
	r := &Registry{Registry: prometheus.NewRegistry(), Service: service, routes: map[string]bool{}}
	register := prometheus.WrapRegistererWith(prometheus.Labels{"service": service}, r.Registry)
	counter := func(name string, labels ...string) *prometheus.CounterVec {
		c := prometheus.NewCounterVec(prometheus.CounterOpts{Name: name, Help: name}, labels)
		register.MustRegister(c)
		return c
	}
	gauge := func(name string) prometheus.Gauge {
		g := prometheus.NewGauge(prometheus.GaugeOpts{Name: name, Help: name})
		register.MustRegister(g)
		return g
	}
	gaugeVec := func(name string, labels ...string) *prometheus.GaugeVec {
		g := prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: name, Help: name}, labels)
		register.MustRegister(g)
		return g
	}
	histogram := func(name string, buckets []float64, labels ...string) *prometheus.HistogramVec {
		h := prometheus.NewHistogramVec(prometheus.HistogramOpts{Name: name, Help: name, Buckets: buckets}, labels)
		register.MustRegister(h)
		return h
	}
	r.httpRequests = counter("astra_http_requests_total", "route", "method", "status_class", "outcome")
	r.httpDuration = histogram("astra_http_request_duration_seconds", transportBuckets, "route", "method")
	r.httpFlight = gauge("astra_http_in_flight")
	r.rpcRequests = counter("astra_grpc_requests_total", "rpc_method", "rpc_direction", "destination_service", "grpc_code")
	r.rpcDuration = histogram("astra_grpc_request_duration_seconds", transportBuckets, "rpc_method", "rpc_direction", "destination_service")
	r.rpcFlight = gaugeVec("astra_grpc_in_flight", "rpc_direction")
	r.sseFlight = gauge("astra_sse_connections")
	r.sseDuration = histogram("astra_sse_connection_duration_seconds", transportBuckets, "outcome")
	r.judgeExecutions = counter("astra_judge_executions_total", "verdict")
	h := histogram("astra_judge_execution_duration_seconds", judgeBuckets)
	r.judgeDuration = h.WithLabelValues()
	r.judgeFlight = gauge("astra_judge_in_flight")
	r.verdicts = counter("astra_submission_verdicts_persisted_total", "verdict")
	r.failures = counter("astra_platform_failures_total", "component", "operation", "reason")
	r.outboxPending = gaugeVec("astra_outbox_pending")
	r.outboxAge = gaugeVec("astra_outbox_oldest_pending_age_seconds")
	r.outboxExhausted = gaugeVec("astra_outbox_exhausted")
	r.lag = gaugeVec("astra_kafka_consumer_lag", "consumer_group", "topic")
	r.observationSuccess = gaugeVec("astra_observation_success", "source")
	r.observationLast = gaugeVec("astra_observation_last_success_timestamp_seconds", "source")
	register.MustRegister(collectors.NewGoCollector(), collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}))
	return r
}
func (r *Registry) Handler() http.Handler {
	return promhttp.HandlerFor(r.Registry, promhttp.HandlerOpts{MaxRequestsInFlight: 2, Timeout: 5 * time.Second})
}

// RegisterRoute consumes only the trusted router inventory, never a request path.
func (r *Registry) RegisterRoute(method, route string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.routes) < 60 {
		r.routes[Method(method)+" "+route] = true
	}
}
func (r *Registry) route(method, route string) string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.routes[Method(method)+" "+route] {
		return route
	}
	return "unmatched"
}
func Method(value string) string {
	switch value {
	case "GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "CONNECT", "TRACE":
		return value
	default:
		return "unknown"
	}
}
func RPCMethod(value string) string {
	switch value {
	case "/auth.v1.PublicUserService/ResolvePublicUser", "/problem.v1.ProblemService/GetProblem", "/problem.v1.ProblemService/GetTestCase", "/judge.v1.JudgeService/RunCode", "/pb.Executor/Exec", "/pb.Executor/ExecStream", "/pb.Executor/FileList", "/pb.Executor/FileGet", "/pb.Executor/FileAdd", "/pb.Executor/FileDelete":
		return value
	default:
		return "unknown"
	}
}
func Destination(value string) string {
	switch value {
	case "auth-service", "problem-service", "judge-worker", "executor":
		return value
	default:
		return "unknown"
	}
}
func Verdict(value string) string {
	switch value {
	case "ACCEPTED", "WRONG_ANSWER", "COMPILATION_ERROR", "RUNTIME_ERROR", "TIME_LIMIT_EXCEEDED", "MEMORY_LIMIT_EXCEEDED", "OUTPUT_LIMIT_EXCEEDED", "SYSTEM_ERROR":
		return value
	default:
		return "unknown"
	}
}
func outcome(value string) string {
	switch value {
	case "success", "rejected", "throttled", "platform_failure", "panic":
		return value
	default:
		return "unknown"
	}
}
func streamOutcome(value string) string {
	switch value {
	case "terminal", "cancelled", "write_failed", "shutdown", "panic":
		return value
	default:
		return "unknown"
	}
}
func RPCCode(value string) string {
	switch value {
	case "OK", "Canceled", "Unknown", "InvalidArgument", "DeadlineExceeded", "NotFound", "AlreadyExists", "PermissionDenied", "ResourceExhausted", "FailedPrecondition", "Aborted", "OutOfRange", "Unimplemented", "Internal", "Unavailable", "DataLoss", "Unauthenticated":
		return value
	default:
		return "Unknown"
	}
}

type HTTPRequest struct {
	registry                   *Registry
	ordinary, stream, finished bool
	opened                     time.Time
}

func (r *Registry) BeginHTTP() *HTTPRequest {
	if r == nil {
		return nil
	}
	r.httpFlight.Inc()
	return &HTTPRequest{registry: r, ordinary: true}
}
func (q *HTTPRequest) EstablishStream() {
	if q == nil || q.stream || q.finished {
		return
	}
	q.registry.httpFlight.Dec()
	q.ordinary = false
	q.stream = true
	q.opened = time.Now()
	q.registry.sseFlight.Inc()
}
func (q *HTTPRequest) Balance() {
	if q == nil || q.finished {
		return
	}
	if q.ordinary {
		q.registry.httpFlight.Dec()
	}
	if q.stream {
		q.registry.sseFlight.Dec()
	}
	q.finished = true
}
func (q *HTTPRequest) Finish(route, method string, status int, result, streamResult string, duration time.Duration) {
	if q == nil || q.finished {
		return
	}
	r := q.registry
	method = Method(method)
	route = r.route(method, route)
	class := "unknown"
	if status >= 100 && status <= 599 {
		class = strconv.Itoa(status/100) + "xx"
	}
	r.httpRequests.WithLabelValues(route, method, class, outcome(result)).Inc()
	if q.stream {
		r.sseDuration.WithLabelValues(streamOutcome(streamResult)).Observe(time.Since(q.opened).Seconds())
	} else {
		r.httpDuration.WithLabelValues(route, method).Observe(duration.Seconds())
	}
	if result == "platform_failure" || result == "panic" {
		r.Failure("http", "request", result)
	}
	q.Balance()
}
func (r *Registry) BeginRPC(method, direction, destination string) func(string, string) {
	if r == nil {
		return func(string, string) {}
	}
	method = RPCMethod(method)
	destination = Destination(destination)
	if direction != "client" && direction != "server" {
		direction = "unknown"
	}
	r.rpcFlight.WithLabelValues(direction).Inc()
	start := time.Now()
	var once sync.Once
	return func(code, result string) {
		once.Do(func() {
			code = RPCCode(code)
			r.rpcFlight.WithLabelValues(direction).Dec()
			r.rpcRequests.WithLabelValues(method, direction, destination, code).Inc()
			r.rpcDuration.WithLabelValues(method, direction, destination).Observe(time.Since(start).Seconds())
			if result == "platform_failure" {
				r.Failure("grpc", "request", "platform_failure")
			}
		})
	}
}
func (r *Registry) BeginJudge() func(string) {
	if r == nil {
		return func(string) {}
	}
	r.judgeFlight.Inc()
	start := time.Now()
	var once sync.Once
	return func(verdict string) {
		once.Do(func() {
			verdict = Verdict(verdict)
			r.judgeFlight.Dec()
			r.judgeExecutions.WithLabelValues(verdict).Inc()
			r.judgeDuration.Observe(time.Since(start).Seconds())
			if verdict == "SYSTEM_ERROR" {
				r.Failure("judge", "execute", "system_error")
			}
		})
	}
}
func (r *Registry) PersistedVerdict(verdict string) {
	if r != nil {
		r.verdicts.WithLabelValues(Verdict(verdict)).Inc()
	}
}
func (r *Registry) Failure(component, operation, reason string) {
	if r == nil {
		return
	}
	component = category(component, "http", "grpc", "judge", "outbox", "result")
	operation = category(operation, "request", "execute", "prepare", "publish", "persist")
	reason = category(reason, "platform_failure", "panic", "system_error", "dependency", "timeout", "invalid_metadata")
	r.failures.WithLabelValues(component, operation, reason).Inc()
}
func category(value string, allowed ...string) string {
	for _, item := range allowed {
		if value == item {
			return value
		}
	}
	return "unknown"
}
