package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/IBM/sarama"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/logger"
	"go-judge-system/services/submission/internal/domain/entity"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRelayRestartKeepsOriginalBytesAndAcknowledgementSplit(t *testing.T) {
	const id = "12345678-1234-4234-8234-123456789abc"
	raw := []byte(` {"source_code":"SHORT_SOURCE_SENTINEL", "attempt_id":"22345678-1234-4234-8234-123456789abc", "correlation_id":"` + id + `", "future_property":true} `)
	message := &entity.OutboxMessage{ID: 3, AggregateID: 1, Topic: "judge.submission.jobs", Payload: raw}
	path := filepath.Join(t.TempDir(), "relay.jsonl")
	log := logger.NewLogger(config.LoggerConfig{Filename: path}, "release")
	marks, sends := 0, 0
	repo := &relayOutboxRepository{getPendingFn: func(context.Context, int) ([]*entity.OutboxMessage, error) {
		return []*entity.OutboxMessage{message}, nil
	}, markPublishedFn: func(context.Context, int64) error {
		marks++
		if marks == 1 {
			return errors.New("SHORT_STATUS_WRITE_SENTINEL")
		}
		return nil
	}}
	producer := &relaySyncProducer{sendMessageFn: func(msg *sarama.ProducerMessage) (int32, int64, error) {
		sends++
		value, err := msg.Value.Encode()
		if err != nil || string(value) != string(raw) {
			t.Fatal("persisted bytes rewritten")
		}
		key, _ := msg.Key.Encode()
		if string(key) != "1" {
			t.Fatal("partition key changed")
		}
		return 0, int64(sends), nil
	}}
	NewOutboxRelay(repo, producer, log).processPendingMessages(context.Background())
	NewOutboxRelay(repo, producer, log).processPendingMessages(context.Background())
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		if row["correlation_id"] != id {
			t.Fatal("restart lost persisted correlation")
		}
		counts[row["event"].(string)]++
	}
	if counts["outbox.message.broker_acknowledged"] != 2 || counts["outbox.message.status_update_failed"] != 1 || counts["outbox.message.published"] != 1 || sends != 2 || message.RetryCount != 0 {
		t.Fatal(counts)
	}
	if strings.Contains(string(data), "SHORT_") {
		t.Fatal("payload/dependency detail logged")
	}
}
