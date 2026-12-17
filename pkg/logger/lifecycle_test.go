package logger

import (
	"context"
	"encoding/json"
	"go-judge-system/pkg/config"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestServiceStartedRequiresAllOwnedReadinessAndNoCancellation(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "lifecycle.jsonl")
		log := NewLogger(config.LoggerConfig{Filename: path}, "release")
		ctx, cancel := context.WithCancel(context.Background())
		first, second := make(chan struct{}), make(chan struct{})
		done := ServiceStarted(ctx, log, first, second)
		close(first)
		select {
		case <-done:
			t.Fatal("started before all owned gates")
		default:
		}
		if cancelled {
			cancel()
		} else {
			close(second)
		}
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("readiness observer stuck")
		}
		cancel()
		data, _ := os.ReadFile(path)
		if cancelled {
			if len(data) != 0 {
				t.Fatal("false startup success")
			}
			continue
		}
		var row map[string]any
		if err := json.Unmarshal(data, &row); err != nil {
			t.Fatal(err)
		}
		if row["event"] != "service.started" {
			t.Fatal(row)
		}
	}
}
