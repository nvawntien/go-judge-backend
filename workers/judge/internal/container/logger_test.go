package container

import (
	"encoding/json"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/logger"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManagedWorkerLoggerUsesJSONAndProcessIdentity(t *testing.T) {
	cfg, err := config.LoadConfig("../../../../infra/kubernetes/base/config/judge-worker")
	if err != nil {
		t.Fatal(err)
	}
	if ProvideLoggerMode(cfg) != "release" {
		t.Fatal("managed Worker selected console mode")
	}
	cfg.Logger.Filename = filepath.Join(t.TempDir(), "worker.jsonl")
	cfg.Logger.Environment = "s2"
	revision := "sha-" + strings.Repeat("a", 40)
	logger.ConfigureIdentity(cfg, "judge-worker", revision)
	log := logger.NewLogger(ProvideLoggerConfig(cfg), ProvideLoggerMode(cfg))
	log.Info("Worker logger regression")
	data, err := os.ReadFile(cfg.Logger.Filename)
	if err != nil {
		t.Fatal(err)
	}
	var record map[string]any
	if err := json.Unmarshal(data, &record); err != nil {
		t.Fatalf("managed output is not JSON: %v", err)
	}
	if record["service"] != "judge-worker" || record["environment"] != "s2" || record["version"] != revision {
		t.Fatal(record)
	}
}
