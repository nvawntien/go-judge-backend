package kafka

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"go-judge-system/pkg/config"
	pkgjudge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/requestctx"

	"github.com/IBM/sarama"
	"go.uber.org/zap"
)

// DLTPublisher publishes failed messages to the Dead Letter Topic (DLT)
// for manual inspection and potential reprocessing.
type DLTPublisher struct {
	producer sarama.SyncProducer
	topic    string
	logger   *zap.Logger
}

// DLTMessage wraps the original message with error metadata.
type DLTMessage struct {
	OriginalTopic     string          `json:"original_topic"`
	OriginalPartition int32           `json:"original_partition"`
	OriginalOffset    int64           `json:"original_offset"`
	OriginalKey       string          `json:"original_key"`
	OriginalValue     json.RawMessage `json:"original_value"`
	OriginalEncoding  string          `json:"original_value_encoding,omitempty"`
	ErrorMessage      string          `json:"error_message"`
	RetryCount        int             `json:"retry_count"`
}

func NewDLTPublisher(
	producer sarama.SyncProducer,
	kafkaCfg config.KafkaConfig,
	logger *zap.Logger,
) *DLTPublisher {
	topic := strings.TrimSpace(kafkaCfg.DLTTopic)
	if topic == "" {
		topic = "judge.submission.dlt"
	}

	return &DLTPublisher{
		producer: producer,
		topic:    topic,
		logger:   logger,
	}
}

// Publish sends a failed message to the DLT with error context.
func (p *DLTPublisher) Publish(ctx context.Context, originalMsg *sarama.ConsumerMessage, errMsg string, retryCount int) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.producer == nil {
		return errors.New("DLT Kafka producer not configured")
	}
	dltPayload := DLTMessage{
		OriginalTopic:     originalMsg.Topic,
		OriginalPartition: originalMsg.Partition,
		OriginalOffset:    originalMsg.Offset,
		OriginalKey:       string(originalMsg.Key),
		OriginalValue:     originalMsg.Value,
		ErrorMessage:      errMsg,
		RetryCount:        retryCount,
	}
	if !json.Valid(originalMsg.Value) || !utf8.Valid(originalMsg.Value) {
		// RawMessage cannot encode malformed JSON. A base64 string
		// preserves the exact source bytes, including invalid UTF-8.
		dltPayload.OriginalValue = json.RawMessage(strconv.Quote(base64.StdEncoding.EncodeToString(originalMsg.Value)))
		dltPayload.OriginalEncoding = "base64"
	}

	value, err := json.Marshal(dltPayload)
	if err != nil {
		return fmt.Errorf("marshal DLT payload: %w", err)
	}

	msg := &sarama.ProducerMessage{
		Topic: p.topic,
		Key:   sarama.ByteEncoder(originalMsg.Key),
		Value: sarama.ByteEncoder(value),
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	_, _, err = p.producer.SendMessage(msg)
	if err != nil {
		return fmt.Errorf("publish to DLT: %w", err)
	}

	logCtx := pkgjudge.PayloadContext(ctx, originalMsg.Value)
	kind := "dependency"
	if id, _ := requestctx.Correlation(logCtx); id == "" {
		kind = "invalid_metadata"
	}
	logger.FromAttempt(logCtx, p.logger, pkgjudge.PayloadAttemptID(originalMsg.Value)).Warn("Judge message sent to dead letter topic",
		zap.String("topic", originalMsg.Topic), zap.Int32("partition", originalMsg.Partition), zap.Int64("offset", originalMsg.Offset), zap.Int("retry_count", retryCount), zap.String("error_type", kind))

	return nil
}
