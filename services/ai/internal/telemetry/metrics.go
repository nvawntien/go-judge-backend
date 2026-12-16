// Package telemetry records bounded operational metrics for the AI service.
package telemetry

import (
	"math"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"go-judge-system/pkg/metrics"
)

var registry = metrics.New("ai-service")

var (
	askRequests      = counter("astra_ai_ask_requests_total", "Assistant requests by outcome.", "outcome")
	askDuration      = histogram("astra_ai_ask_duration_seconds", "Assistant request duration.", "outcome")
	providerRequests = counter("astra_ai_provider_requests_total", "Provider HTTP requests by operation and response outcome.", "operation", "outcome")
	providerDuration = histogram("astra_ai_provider_duration_seconds", "Provider HTTP request and response duration.", "operation")
	providerCost     = counter("astra_ai_provider_reported_cost_usd_total", "Provider-reported usage cost in USD.", "operation")
	jevVerdicts      = counter("astra_ai_jev_verdicts_total", "Jev decisions by stage and verdict.", "stage", "verdict")
	cacheLookups     = counter("astra_ai_embedding_cache_lookups_total", "Document embedding cache lookups by outcome.", "outcome")
)

func counter(name, help string, labels ...string) *prometheus.CounterVec {
	metric := prometheus.NewCounterVec(prometheus.CounterOpts{Name: name, Help: help}, labels)
	registry.Registry.MustRegister(metric)
	return metric
}

func histogram(name, help string, labels ...string) *prometheus.HistogramVec {
	metric := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name: name, Help: help, Buckets: []float64{.01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 15, 25, 30},
	}, labels)
	registry.Registry.MustRegister(metric)
	return metric
}

func Handler() http.Handler {
	return registry.Handler()
}

func Ask(outcome string, duration time.Duration) {
	switch outcome {
	case "answered", "no_match", "refused", "fallback", "unauthorized", "invalid_request", "rate_limited", "timeout", "error":
	default:
		outcome = "error"
	}
	askRequests.WithLabelValues(outcome).Inc()
	askDuration.WithLabelValues(outcome).Observe(duration.Seconds())
}

func Provider(operation string, err error, duration time.Duration, cost *float64) {
	switch operation {
	case "embeddings", "chat", "decisions":
	default:
		return
	}
	outcome := "success"
	if err != nil {
		outcome = "error"
	}
	providerRequests.WithLabelValues(operation, outcome).Inc()
	providerDuration.WithLabelValues(operation).Observe(duration.Seconds())
	if cost != nil && *cost >= 0 && !math.IsInf(*cost, 0) {
		providerCost.WithLabelValues(operation).Add(*cost)
	}
}

func Jev(stage, verdict string) {
	switch stage {
	case "question":
		if verdict != "allow" && verdict != "block" {
			verdict = "error"
		}
	case "grounding":
		if verdict != "supported" && verdict != "unsupported" {
			verdict = "error"
		}
	default:
		return
	}
	jevVerdicts.WithLabelValues(stage, verdict).Inc()
}

func Cache(hits, misses int) {
	cacheLookups.WithLabelValues("hit").Add(float64(max(hits, 0)))
	cacheLookups.WithLabelValues("miss").Add(float64(max(misses, 0)))
}
