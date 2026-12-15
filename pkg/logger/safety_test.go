package logger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-judge-system/pkg/config"
	"go-judge-system/pkg/requestctx"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

func TestStructuredIdentityContextAndSensitiveExclusion(t *testing.T) {
	file := filepath.Join(t.TempDir(), "logs.jsonl")
	cfg := config.Config{Logger: config.LoggerConfig{Filename: file, Environment: "s2"}}
	revision := "sha-" + strings.Repeat("a", 40)
	ConfigureIdentity(&cfg, "submission-service", revision)
	base := NewLogger(cfg.Logger, "release")
	ctx := requestctx.WithCorrelation(context.Background(), "12345678-1234-4234-8234-123456789abc", "propagated")
	FromContext(ctx, base).Info("Request completed", zap.String("event", "http.request.completed"), zap.String("source_code", "SENSITIVE_SENTINEL"), zap.Error(errors.New("SENSITIVE_SENTINEL")), zap.String("user_id", "SENSITIVE_SENTINEL"), zap.String("dependency", "SENSITIVE_SENTINEL"), zap.String("outcome", "SENSITIVE_SENTINEL"), zap.Any("payload", map[string]string{"secret": "SENSITIVE_SENTINEL"}))
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "SENSITIVE_SENTINEL") {
		t.Fatal("sensitive field escaped")
	}
	var record map[string]any
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{"service": "submission-service", "environment": "s2", "version": revision, "event": "http.request.completed", "message": "Request completed", "correlation_source": "propagated", "correlation_id": "12345678-1234-4234-8234-123456789abc", "error_type": "dependency"} {
		if record[key] != want {
			t.Fatalf("%s = %v", key, record[key])
		}
	}
	timestamp := record["timestamp"].(string)
	if _, err := time.Parse(time.RFC3339Nano, timestamp); err != nil || !strings.HasSuffix(timestamp, "Z") {
		t.Fatalf("UTC timestamp %s", timestamp)
	}
	invalid := requestctx.WithCorrelation(ctx, "bad", "propagated")
	id, _ := requestctx.Correlation(invalid)
	if id != "12345678-1234-4234-8234-123456789abc" {
		t.Fatal("invalid metadata overwrote context")
	}
}

func TestRecordSizeAndRepetitiveDiagnostics(t *testing.T) {
	file := filepath.Join(t.TempDir(), "bounded.jsonl")
	log := NewLogger(config.LoggerConfig{Filename: file}, "release")
	for i := 0; i < 20; i++ {
		log.Error(strings.Repeat("SENSITIVE_SENTINEL", 2000), zap.String("error", strings.Repeat("SENSITIVE_SENTINEL", 2000)))
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 5 {
		t.Fatalf("got %d repeated records", len(lines))
	}
	for _, line := range lines {
		if len(line)+1 > MaxRecordBytes || strings.Contains(line, "SENSITIVE_SENTINEL") {
			t.Fatal("record not bounded")
		}
		var record map[string]any
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			t.Fatal(err)
		}
		if record["details_truncated"] != true {
			t.Fatal("truncation marker missing")
		}
	}
	limiter := newLimiter()
	now := time.Now()
	limiter.now = func() time.Time { return now }
	for i := 0; i < 8; i++ {
		limiter.allow("fixed", 5)
	}
	now = now.Add(31 * time.Second)
	allowed, suppressed, _ := limiter.allow("fixed", 5)
	if !allowed || suppressed != 3 {
		t.Fatalf("suppression %t %d", allowed, suppressed)
	}
	if allowed, _, _ := limiter.allow("fixed", 5); allowed {
		t.Fatal("repetitive diagnostics exceeded steady rate")
	}
}

func TestIdentityFallbackDoesNotInventDeployment(t *testing.T) {
	if environmentIdentity("unverified SENSITIVE_SENTINEL") != "unknown" || versionIdentity("v-unverified") != "unknown" {
		t.Fatal("unverified identity accepted")
	}
}

func TestSerializedServiceIdentity(t *testing.T) {
	for _, tc := range []struct{ name, input, want string }{
		{"notification", "notification-service", "notification-service"},
		{"learning", "learning-service", "learning-service"},
		{"contest", "contest-service", "contest-service"},
		{"ai", "ai-service", "ai-service"},
		{"arbitrary", "unlisted-service", "unknown"},
		{"empty", "", "unknown"},
		{"case", "Contest-Service", "unknown"},
		{"whitespace", " contest-service ", "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "identity.jsonl")
			log := NewLogger(config.LoggerConfig{Filename: file, Service: tc.input}, "release")
			log.Info("Service identity")
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			var record struct {
				Service string `json:"service"`
			}
			if err := json.Unmarshal(data, &record); err != nil {
				t.Fatal(err)
			}
			if record.Service != tc.want {
				t.Fatalf("serialized service = %q, want %q", record.Service, tc.want)
			}
		})
	}
}

func TestEncodedRecordHardLimitAndBoundedLimiterKeys(t *testing.T) {
	var output bytes.Buffer
	writer := boundedWriter{zapcore.AddSync(&output)}
	data, _ := json.Marshal(map[string]any{"timestamp": "2026-12-04T00:00:00Z", "level": "error", "service": "auth-service", "environment": "s2", "version": "dev", "event": "http.request.completed", "message": "Safe message", "arbitrary_detail": strings.Repeat("SENSITIVE_SENTINEL", 5000)})
	written, err := writer.Write(append(data, '\n'))
	if err != nil || written != len(data)+1 || output.Len() > MaxRecordBytes {
		t.Fatalf("size %d err %v", output.Len(), err)
	}
	var record map[string]any
	if err := json.Unmarshal(output.Bytes(), &record); err != nil {
		t.Fatal(err)
	}
	if record["details_truncated"] != true || record["message"] != "Safe message" || strings.Contains(output.String(), "SENSITIVE_SENTINEL") {
		t.Fatal(record)
	}
	limit := newLimiter()
	for i := 0; i < 1000; i++ {
		limit.allow(strconv.Itoa(i), 5)
	}
	if len(limit.buckets) > 65 {
		t.Fatal("unbounded diagnostic rate keys")
	}
}

func TestContextFieldsCannotOverrideProcessIdentity(t *testing.T) {
	file := filepath.Join(t.TempDir(), "identity.jsonl")
	log := NewLogger(config.LoggerConfig{Filename: file, Service: "auth-service"}, "release")
	log.Named("SENSITIVE_SENTINEL").With(zap.String("service", "SENSITIVE_SENTINEL"), zap.String("event", "http.request.completed")).Info("Safe record")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "SENSITIVE_SENTINEL") {
		t.Fatal("identity or logger name leaked")
	}
}
