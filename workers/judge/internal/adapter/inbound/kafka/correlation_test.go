package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/IBM/sarama"
	"go-judge-system/pkg/config"
	pkgjudge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/requestctx"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJobRetriesRestoreCorrelationAndDLTCoordinates(t *testing.T) {
	const attempt = "22345678-1234-4234-8234-123456789abc"
	path := filepath.Join(t.TempDir(), "retry.jsonl")
	log := logger.NewLogger(config.LoggerConfig{Filename: path}, "release")
	raw := []byte(`{"submission_id":1,"attempt_id":"` + attempt + `","correlation_id":17,"source_code":"SHORT_SOURCE_SENTINEL"}`)
	session := &fakeConsumerGroupSession{}
	calls, sent := 0, 0
	producer := syncProducerFunc{send: func(msg *sarama.ProducerMessage) (int32, int64, error) { sent++; return 0, 11, nil }}
	handler := &judgeJobHandler{maxRetries: 3, logger: log, dltPublisher: NewDLTPublisher(producer, config.KafkaConfig{DLTTopic: "judge.submission.jobs.dlt"}, log), useCase: processJudgeJobFunc(func(ctx context.Context, _ *pkgjudge.JobMessage) error {
		calls++
		id, source := requestctx.Correlation(ctx)
		if id != attempt || source != "legacy_attempt" {
			t.Fatal("retry context lost", id, source)
		}
		return errors.New("SHORT_DEPENDENCY_SENTINEL")
	})}
	if err := handler.handleMessage(session, &sarama.ConsumerMessage{Topic: "judge.submission.jobs", Partition: 2, Offset: 9, Value: raw}); err != nil {
		t.Fatal(err)
	}
	if calls != 3 || sent != 1 || !session.marked || session.metadata != "dlt_forwarded" {
		t.Fatal("offset/retry policy changed")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "SHORT_") {
		t.Fatal("payload/error leaked")
	}
	rows := strings.Split(strings.TrimSpace(string(data)), "\n")
	var last map[string]any
	if err := json.Unmarshal([]byte(rows[len(rows)-1]), &last); err != nil {
		t.Fatal(err)
	}
	if last["correlation_id"] != attempt || last["correlation_source"] != "legacy_attempt" || last["partition"] != float64(2) || last["offset"] != float64(9) || last["retry_count"] != float64(3) {
		t.Fatal(last)
	}
}

func TestMissingDurableIDsRetainCoordinatesWithoutInventedAuthority(t *testing.T) {
	path := filepath.Join(t.TempDir(), "invalid.jsonl")
	log := logger.NewLogger(config.LoggerConfig{Filename: path}, "release")
	session := &fakeConsumerGroupSession{}
	handler := &judgeJobHandler{maxRetries: 1, logger: log, useCase: processJudgeJobFunc(func(context.Context, *pkgjudge.JobMessage) error { return nil })}
	if err := handler.handleMessage(session, &sarama.ConsumerMessage{Topic: "judge.submission.jobs", Partition: 2, Offset: 9, Value: []byte(`{"submission_id":1,"attempt_id":"historical-non-uuid","correlation_id":17}`)}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var row map[string]any
	if err := json.Unmarshal(data, &row); err != nil {
		t.Fatal(err)
	}
	if row["error_type"] != "invalid_metadata" || row["offset"] != float64(9) || row["partition"] != float64(2) || row["correlation_id"] != nil || row["attempt_id"] != nil || !session.marked {
		t.Fatal(row)
	}
}
