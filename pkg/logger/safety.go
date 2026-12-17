package logger

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var safeToken = regexp.MustCompile(`^[a-zA-Z0-9_./:-]{1,128}$`)

func serviceIdentity(value string) string {
	switch value {
	case "auth-service", "problem-service", "submission-service", "judge-worker", "envoy",
		"notification-service", "learning-service", "contest-service", "ai-service":
		return value
	default:
		return "unknown"
	}
}

func environmentIdentity(value string) string {
	switch value {
	case "local", "s2", "s3", "staging", "testing":
		return value
	default:
		return "unknown"
	}
}

func versionIdentity(value string) string {
	if value == "dev" {
		return value
	}
	revision := strings.TrimPrefix(value, "sha-")
	if len(revision) == 40 && strings.Trim(revision, "0123456789abcdef") == "" {
		return value
	}
	return "unknown"
}

// The core enforces the shared field policy for existing injected Zap callers.
// Error values and object marshalers never reach the encoder.
type safeCore struct {
	zapcore.Core
	identity []zap.Field
	fields   []zap.Field
	limiter  *limiter
}

func (c *safeCore) With(fields []zapcore.Field) zapcore.Core {
	copyCore := *c
	copyCore.fields = append(append([]zap.Field{}, c.fields...), safeFields(fields)...)
	return &copyCore
}

func (c *safeCore) Check(entry zapcore.Entry, checked *zapcore.CheckedEntry) *zapcore.CheckedEntry {
	if c.Enabled(entry.Level) {
		return checked.AddCore(entry, c)
	}
	return checked
}

func (c *safeCore) Write(entry zapcore.Entry, fields []zapcore.Field) error {
	fatal := entry.Level >= zap.DPanicLevel
	if entry.Level > zap.ErrorLevel {
		entry.Level = zap.ErrorLevel
	}
	fields = append(append([]zap.Field{}, c.fields...), safeFields(fields)...)
	event, dependency, route := "service.diagnostic", "unknown", ""
	status := int64(0)
	errorType := "unclassified"
	unique := make(map[string]zap.Field, len(fields))
	for _, field := range fields {
		unique[field.Key] = field
		switch field.Key {
		case "event":
			event = field.String
		case "dependency":
			dependency = field.String
		case "http_route":
			route = field.String
		case "http_status":
			status = field.Integer
		case "error_type":
			errorType = field.String
		}
	}
	unique["event"] = zap.String("event", event)
	completion := event == "http.request.completed" || event == "grpc.request.completed" || event == "sse.connection.closed"
	lifecycle := event == "service.started" || event == "service.shutdown.completed" || errorType == "shutdown"
	healthFailure := route == "/health" && (status >= 400 || entry.Level >= zap.WarnLevel)
	if !fatal && !lifecycle && (healthFailure || (entry.Level >= zap.WarnLevel && !completion)) {
		burst := 5
		key := event + "/" + dependency + "/" + errorType + "/" + strconv.Itoa(int(entry.Level))
		// Existing diagnostics have no semantic event. Their compiled call site
		// distinguishes independent failures without using arbitrary messages.
		if event == "service.diagnostic" {
			key += "/" + entry.Caller.TrimmedPath()
		}
		if healthFailure {
			burst, key = 1, "health.probe.failed"
		}
		allowed, suppressed, evicted := c.limiter.allow(key, burst)
		if evicted > 0 {
			summary := entry
			summary.Level = zap.WarnLevel
			summary.LoggerName = ""
			summary.Stack = ""
			summary.Message = "Repetitive diagnostic suppression summarized"
			summaryFields := append(append([]zap.Field{}, c.identity...), zap.String("event", "service.diagnostic"), zap.Int("suppressed_count", evicted))
			if err := c.Core.Write(summary, summaryFields); err != nil {
				return err
			}
		}
		if !allowed {
			return nil
		}
		if suppressed > 0 {
			unique["suppressed_count"] = zap.Int("suppressed_count", suppressed)
		}
	}

	if len(entry.Message) > 512 || strings.ContainsAny(entry.Message, "\x1b\r\n") {
		entry.Message = "Diagnostic details omitted"
		unique["details_truncated"] = zap.Bool("details_truncated", true)
	}
	entry.Stack = ""
	entry.LoggerName = ""
	fields = append([]zap.Field{}, c.identity...)
	for _, field := range unique {
		fields = append(fields, field)
	}
	return c.Core.Write(entry, fields)
}

func safeFields(fields []zap.Field) []zap.Field {
	result := make([]zap.Field, 0, len(fields))
	for _, field := range fields {
		if field.Type == zapcore.ErrorType {
			result = append(result, zap.String("error_type", "dependency"))
			continue
		}
		switch field.Key {
		case "submission_id", "problem_id", "outbox_message_id", "partition", "offset", "retry_count", "http_status", "app_code", "response_bytes", "suppressed_count":
			if field.Type == zapcore.Int64Type || field.Type == zapcore.Int32Type {
				result = append(result, field)
			}
		case "duration_ms", "execution_duration_ms":
			if field.Type == zapcore.Float64Type || field.Type == zapcore.Int64Type {
				result = append(result, field)
			}
		case "details_truncated":
			if field.Type == zapcore.BoolType {
				result = append(result, field)
			}
		case "correlation_id", "attempt_id":
			if id, err := uuid.Parse(field.String); field.Type == zapcore.StringType && err == nil && id.String() == field.String {
				result = append(result, field)
			}
		case "event", "dependency", "http_method", "http_route", "rpc_method", "rpc_direction", "destination_service", "grpc_code", "outcome", "error_code", "error_type", "topic", "verdict", "correlation_source":
			if field.Type == zapcore.StringType && safeToken.MatchString(field.String) {
				if allowed, bounded := diagnosticValues[field.Key]; bounded && !slices.Contains(allowed, field.String) {
					field.String = "unknown"
					if field.Key == "event" {
						field.String = "service.diagnostic"
					}
				}
				if field.Key == "error_code" && field.String != "panic" && (len(field.String) != 5 || strings.Trim(field.String, "0123456789") != "") {
					field.String = "unknown"
				}
				result = append(result, field)
			}
		}
	}
	return result
}

type limitBucket struct {
	start             time.Time
	lastSeen          time.Time
	count, suppressed int
}
type limiter struct {
	sync.Mutex
	buckets map[string]limitBucket
	now     func() time.Time
}

func newLimiter() *limiter { return &limiter{buckets: make(map[string]limitBucket), now: time.Now} }

func (l *limiter) allow(key string, burst int) (bool, int, int) {
	l.Lock()
	defer l.Unlock()
	// Eviction gives each newly observed category its own first visibility.
	// Retained counts stay category-specific; eviction emits an aggregate summary.
	evicted := 0
	if _, exists := l.buckets[key]; !exists && len(l.buckets) >= 64 {
		var oldestKey string
		var oldest time.Time
		for candidate, bucket := range l.buckets {
			if oldestKey == "" || bucket.lastSeen.Before(oldest) {
				oldestKey, oldest = candidate, bucket.lastSeen
			}
		}
		evicted = l.buckets[oldestKey].suppressed
		delete(l.buckets, oldestKey)
	}
	now := l.now()
	bucket := l.buckets[key]
	bucket.lastSeen = now
	if now.Sub(bucket.start) >= 30*time.Second {
		suppressed := bucket.suppressed
		nextBurst := burst
		if !bucket.start.IsZero() {
			nextBurst = 1
		}
		bucket = limitBucket{start: now, lastSeen: now, count: burst - nextBurst}
		bucket.count++
		l.buckets[key] = bucket
		return true, suppressed, evicted
	}
	if bucket.count >= burst {
		bucket.suppressed++
		l.buckets[key] = bucket
		return false, 0, evicted
	}
	bucket.count++
	l.buckets[key] = bucket
	return true, 0, evicted
}

// These values are chosen by application code. Unrecognized values receive a
// bounded diagnostic category rather than dependency-provided text.
var diagnosticValues = map[string][]string{
	"event": {
		"http.request.completed",
		"grpc.request.completed",
		"submission.created",
		"submission.rejudge.requested",
		"outbox.message.broker_acknowledged",
		"outbox.message.published",
		"outbox.message.publish_failed",
		"outbox.message.status_update_failed",
		"judge.execution.started",
		"judge.execution.completed",
		"judge.result.published",
		"submission.verdict.persisted",
		"service.started",
		"service.shutdown.completed",
		"sse.connection.opened",
		"sse.connection.closed",
		"service.diagnostic",
	},
	"dependency": {
		"postgres",
		"redis",
		"kafka",
		"minio",
		"smtp",
		"problem-service",
		"auth-service",
		"submission-service",
		"judge-worker",
		"executor",
		"go-judge",
		"filesystem",
		"unknown",
	},
	"error_type": {
		"configuration",
		"runtime",
		"shutdown",
		"panic",
		"application",
		"client",
		"rate_limit",
		"stream_write",
		"dependency",
		"unclassified",
		"invalid_metadata",
		"storage",
		"transport",
		"unknown",
	},
	"outcome": {
		"success",
		"rejected",
		"throttled",
		"platform_failure",
		"panic",
		"terminal",
		"cancelled",
		"write_failed",
		"shutdown",
		"retry",
		"failed",
		"unknown",
	},
	"correlation_source": {
		"gateway",
		"internal_generated",
		"propagated",
		"legacy_attempt",
	},
	"http_method": {
		"GET",
		"POST",
		"PUT",
		"PATCH",
		"DELETE",
		"HEAD",
		"OPTIONS",
		"CONNECT",
		"TRACE",
		"unknown",
	},
	"topic": {
		"judge.submission.jobs",
		"judge.submission.results",
		"judge.submission.jobs.dlt",
		"judge.submission.results.dlt",
		"unknown",
	},
	"verdict": {
		"PENDING",
		"JUDGING",
		"ACCEPTED",
		"WRONG_ANSWER",
		"TIME_LIMIT_EXCEEDED",
		"MEMORY_LIMIT_EXCEEDED",
		"COMPILATION_ERROR",
		"RUNTIME_ERROR",
		"SYSTEM_ERROR",
		"OUTPUT_LIMIT_EXCEEDED",
		"unknown",
	},
}
