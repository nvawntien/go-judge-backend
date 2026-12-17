package outbox

import (
	"context"
	"strconv"
	"sync"
	"time"

	pkgjudge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/requestctx"
	"go-judge-system/services/submission/internal/application/port/outbound"

	"github.com/IBM/sarama"
	"go.uber.org/zap"
)

const maxPublishRetries = 5

type OutboxRelay struct {
	metrics   *metrics.Registry
	ready     chan struct{}
	readyOnce sync.Once
	repo      outbound.OutboxRepository
	producer  sarama.SyncProducer
	logger    *zap.Logger
}

func NewOutboxRelay(repo outbound.OutboxRepository, producer sarama.SyncProducer, logger *zap.Logger) *OutboxRelay {
	return NewOutboxRelayWithMetrics(repo, producer, logger, nil)
}

func NewOutboxRelayWithMetrics(repo outbound.OutboxRepository, producer sarama.SyncProducer, logger *zap.Logger, registry *metrics.Registry) *OutboxRelay {
	return &OutboxRelay{
		metrics:  registry,
		ready:    make(chan struct{}),
		repo:     repo,
		producer: producer,
		logger:   logger,
	}
}

func (r *OutboxRelay) Start(ctx context.Context, pollInterval time.Duration) error {
	r.logger.Info("starting outbox relay", zap.Duration("interval", pollInterval))

	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	r.readyOnce.Do(func() {
		if r.ready != nil {
			close(r.ready)
		}
	})

	for {
		select {
		case <-ctx.Done():
			r.logger.Info("stopping outbox relay")
			return nil
		case <-ticker.C:
			r.processPendingMessages(ctx)
		}
	}
}

func (r *OutboxRelay) processPendingMessages(ctx context.Context) {
	// Fetch up to 100 pending messages at a time
	messages, err := r.repo.GetPending(ctx, 100)
	if err != nil {
		r.logger.Error("failed to get pending outbox messages", zap.Error(err))
		return
	}

	for _, msg := range messages {
		// Stop processing if context is cancelled
		select {
		case <-ctx.Done():
			return
		default:
		}

		// Messages at the retry limit are skipped without logging on every poll.
		if msg.RetryCount >= maxPublishRetries {
			continue // In a real system you'd move this to a DLQ or trigger alerts
		}

		logCtx := pkgjudge.PayloadContext(ctx, msg.Payload)
		log := logger.FromAttempt(logCtx, r.logger, pkgjudge.PayloadAttemptID(msg.Payload)).With(
			zap.Int64("outbox_message_id", msg.ID), zap.Int64("submission_id", msg.AggregateID), zap.String("topic", msg.Topic))

		if id, _ := requestctx.Correlation(logCtx); id == "" {
			log.Warn("Durable correlation unavailable", zap.String("error_type", "invalid_metadata"))
		}

		kafkaMsg := &sarama.ProducerMessage{
			Topic: msg.Topic,
			Key:   sarama.StringEncoder(strconv.FormatInt(msg.AggregateID, 10)),
			Value: sarama.ByteEncoder(msg.Payload),
		}

		partition, offset, err := r.producer.SendMessage(kafkaMsg)
		if err != nil {
			r.metrics.Failure("outbox", "publish", "dependency")
			log.Error("failed to publish outbox message",
				zap.String("event", "outbox.message.publish_failed"),
				zap.Int64("outbox_message_id", msg.ID),
				zap.Int64("submission_id", msg.AggregateID),
				zap.String("topic", msg.Topic),
				zap.Int("retry_count", msg.RetryCount),
				zap.Error(err),
			)

			if markErr := r.repo.MarkFailed(ctx, msg.ID, err.Error()); markErr != nil {
				log.Error("failed to persist outbox publish failure",
					zap.Int64("outbox_message_id", msg.ID),
					zap.Int64("submission_id", msg.AggregateID),
					zap.String("topic", msg.Topic),
					zap.Int("retry_count", msg.RetryCount),
					zap.Error(markErr),
				)
				continue
			}

			resultingRetryCount := msg.RetryCount + 1
			if resultingRetryCount == maxPublishRetries {
				log.Error("outbox message reached retry limit",
					zap.Int64("outbox_message_id", msg.ID),
					zap.Int64("submission_id", msg.AggregateID),
					zap.String("topic", msg.Topic),
					zap.Int("retry_count", resultingRetryCount),
					zap.Error(err),
				)
			}
			continue
		}

		log.Info("Outbox broker acknowledged", zap.String("event", "outbox.message.broker_acknowledged"), zap.Int32("partition", partition), zap.Int64("offset", offset))

		// Mark as published on success
		if err := r.repo.MarkPublished(ctx, msg.ID); err != nil {
			r.metrics.Failure("outbox", "persist", "dependency")
			log.Error("failed to mark outbox message as published",
				zap.String("event", "outbox.message.status_update_failed"),
				zap.Int64("outbox_message_id", msg.ID),
				zap.Int64("submission_id", msg.AggregateID),
				zap.String("topic", msg.Topic),
				zap.Int("retry_count", msg.RetryCount),
				zap.Error(err),
			)
			// At this point we might have published to Kafka but failed to update status in DB.
			// The transaction outbox pattern naturally handles this by guaranteeing at-least-once delivery.
			// The consumer MUST handle idempotency (which we implemented via AttemptID in Worker Phase 2).
		} else {
			log.Info("published outbox message",
				zap.String("event", "outbox.message.published"),
				zap.Int64("outbox_message_id", msg.ID),
				zap.Int64("submission_id", msg.AggregateID),
				zap.String("topic", msg.Topic),
				zap.Int("retry_count", msg.RetryCount),
				zap.Int32("partition", partition),
				zap.Int64("offset", offset),
			)
		}
	}
}

func (r *OutboxRelay) Ready() <-chan struct{} { return r.ready }
