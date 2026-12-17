package testkit

import (
	"encoding/json"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/domain/entity"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func EventAssets() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Clean(filepath.Join(filepath.Dir(file), "../../../../docs/architecture/contracts/events"))
}
func EventRecord(t testing.TB, name string) base.Record {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(EventAssets(), "examples.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		Name, Topic, Key string
		Event            json.RawMessage
	}
	if err = json.Unmarshal(raw, &rows); err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.Name == name {
			return base.Record{Key: row.Key, Value: row.Event, Position: entity.Position{Topic: row.Topic}}
		}
	}
	t.Fatal("unknown accepted example")
	return base.Record{}
}
