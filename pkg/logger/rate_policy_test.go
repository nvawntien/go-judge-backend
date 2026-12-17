package logger

import (
	"bytes"
	"encoding/json"
	"errors"
	"go-judge-system/pkg/config"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func ratePolicyLogger(t *testing.T) (*zap.Logger, func() []map[string]any) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "policy.jsonl")
	log := NewLogger(config.LoggerConfig{Filename: path}, "release")
	return log, func() []map[string]any {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		decoder := json.NewDecoder(bytes.NewReader(data))
		var records []map[string]any
		for decoder.More() {
			var record map[string]any
			if err := decoder.Decode(&record); err != nil {
				t.Fatal(err)
			}
			records = append(records, record)
		}
		return records
	}
}

func TestInfoDiagnosticsDoNotSuppressFirstFailure(t *testing.T) {
	log, read := ratePolicyLogger(t)
	for i := 0; i < 10; i++ {
		log.Info("Worker startup or ordinary processing")
	}
	log.Error("First processing failure")
	errors := 0
	for _, record := range read() {
		if record["level"] == "error" {
			errors++
		}
	}
	if errors != 1 {
		t.Fatalf("first ERROR suppressed after INFO diagnostics, error records %d", errors)
	}
}

func emitFailureCategory(log *zap.Logger, category string) {
	log.Error("Dependency operation failed", zap.String("error_type", category))
}

func TestIndependentFailureClassesAndSuppressedCounts(t *testing.T) {
	log, read := ratePolicyLogger(t)
	core := log.Core().(*safeCore)
	now := time.Now()
	core.limiter.now = func() time.Time { return now }
	for i := 0; i < 12; i++ {
		emitFailureCategory(log, "transport")
	}
	emitFailureCategory(log, "storage")
	records := read()
	if len(records) != 6 {
		t.Fatalf("expected five transport failures and first storage failure, got %d", len(records))
	}
	if records[5]["error_type"] != "storage" {
		t.Fatal("independent failure suppressed")
	}
	now = now.Add(31 * time.Second)
	emitFailureCategory(log, "transport")
	records = read()
	if records[len(records)-1]["suppressed_count"] != float64(7) {
		t.Fatalf("suppression count %v", records[len(records)-1])
	}
}

func TestLifecycleAndFatalVisibilityThroughCore(t *testing.T) {
	log, read := ratePolicyLogger(t)
	for i := 0; i < 12; i++ {
		log.Error("Repeated background failure")
	}
	log.Info("Service ready", zap.String("event", "service.started"))
	log.Info("Shutdown complete", zap.String("event", "service.shutdown.completed"))
	// Write a fatal entry through the actual core without invoking os.Exit in the test.
	if err := log.Core().Write(zapcore.Entry{Level: zap.FatalLevel, Message: "Fatal lifecycle failure", Time: time.Now()}, nil); err != nil {
		t.Fatal(err)
	}
	records := read()
	if len(records) != 8 {
		t.Fatalf("lifecycle or fatal visibility lost, records %d", len(records))
	}
	if records[len(records)-1]["message"] != "Fatal lifecycle failure" {
		t.Fatal(records)
	}
}

func TestRateStateRemainsBoundedThroughCore(t *testing.T) {
	log, read := ratePolicyLogger(t)
	for _, dependency := range diagnosticValues["dependency"] {
		for _, category := range diagnosticValues["error_type"] {
			log.Error("Controlled diagnostic class", zap.String("dependency", dependency), zap.String("error_type", category))
		}
	}
	core := log.Core().(*safeCore)
	if len(core.limiter.buckets) > 64 {
		t.Fatalf("limiter keys %d", len(core.limiter.buckets))
	}
	if len(read()) != len(diagnosticValues["dependency"])*len(diagnosticValues["error_type"]) {
		t.Fatal("new failure category lost first visibility")
	}
}

func TestShortDependencyErrorValueExcluded(t *testing.T) {
	log, read := ratePolicyLogger(t)
	log.Error("Dependency operation failed", zap.Error(errors.New("SHORT_SENSITIVE_SENTINEL")))
	records := read()
	data, _ := json.Marshal(records)
	if bytes.Contains(data, []byte("SHORT_SENSITIVE_SENTINEL")) {
		t.Fatal("short error value disclosed")
	}
	if records[0]["message"] != "Dependency operation failed" || records[0]["error_type"] != "dependency" {
		t.Fatal(records)
	}
}

func TestEvictedSuppressionIsReportedThroughCore(t *testing.T) {
	log, read := ratePolicyLogger(t)
	log = log.Named("SHORT_SENSITIVE_LOGGER_NAME")
	core := log.Core().(*safeCore)
	now := time.Now()
	core.limiter.now = func() time.Time { now = now.Add(time.Millisecond); return now }
	for i := 0; i < 8; i++ {
		emitFailureCategory(log, "transport")
	}
	for _, dependency := range diagnosticValues["dependency"] {
		for _, errorType := range diagnosticValues["error_type"] {
			log.Error("Independent failure", zap.String("dependency", dependency), zap.String("error_type", errorType))
		}
	}
	summaries := 0
	for _, row := range read() {
		if row["message"] == "Repetitive diagnostic suppression summarized" {
			summaries++
			if row["suppressed_count"] != float64(3) {
				t.Fatal(row)
			}
			if row["logger"] != nil || row["stacktrace"] != nil {
				t.Fatal("aggregate summary leaked entry details")
			}
			if _, ok := row["correlation_id"]; ok {
				t.Fatal("aggregate summary attributed to another operation")
			}
		}
	}
	if summaries != 1 {
		t.Fatalf("summary count %d", summaries)
	}
}

func TestLegacyCallSitesKeepFirstFailureVisible(t *testing.T) {
	log, read := ratePolicyLogger(t)
	for i := 0; i < 12; i++ {
		log.Error("First static failure", zap.Error(errors.New("SHORT_SENSITIVE_SENTINEL")))
	}
	log.Error("Independent static failure", zap.Error(errors.New("SHORT_SENSITIVE_SENTINEL")))
	rows := read()
	if len(rows) != 6 || rows[5]["message"] != "Independent static failure" {
		t.Fatal("independent caller was suppressed")
	}
}
