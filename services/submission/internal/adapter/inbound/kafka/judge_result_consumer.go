package kafka

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"go-judge-system/pkg/config"
	pkgjudge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/requestctx"
	inbound "go-judge-system/services/submission/internal/application/port/inbound/result"
	"go-judge-system/services/submission/internal/domain"

	"github.com/IBM/sarama"
	"go.uber.org/zap"
)

const (
	defaultResultMaxRetries    = 3
	defaultResultRetryBaseWait = 500 * time.Millisecond
)

type JudgeResultConsumer struct {
	ready        chan struct{}
	readyOnce    sync.Once
	group        sarama.ConsumerGroup
	topic        string
	useCase      inbound.ApplyJudgeResultUseCase
	dltPublisher *DLTPublisher
	maxRetries   int
	logger       *zap.Logger
}

func NewJudgeResultConsumer(
	group sarama.ConsumerGroup,
	kafkaCfg config.KafkaConfig,
	useCase inbound.ApplyJudgeResultUseCase,
	dltPublisher *DLTPublisher,
	logger *zap.Logger,
) *JudgeResultConsumer {
	topic := strings.TrimSpace(kafkaCfg.ResultTopic)
	if topic == "" {
		topic = "judge.submission.results"
	}

	return &JudgeResultConsumer{
		ready:        make(chan struct{}),
		group:        group,
		topic:        topic,
		useCase:      useCase,
		dltPublisher: dltPublisher,
		maxRetries:   defaultResultMaxRetries,
		logger:       logger,
	}
}

func (c *JudgeResultConsumer) Start(ctx context.Context) error {
	handler := &judgeResultHandler{
		onReady: func() {
			c.readyOnce.Do(func() {
				if c.ready != nil {
					close(c.ready)
				}
			})
		},
		useCase:    c.useCase,
		maxRetries: c.maxRetries,
		logger:     c.logger,
	}

	if c.dltPublisher != nil {
		handler.dltPublisher = c.dltPublisher
	}
	for {
		if err := c.group.Consume(ctx, []string{c.topic}, handler); err != nil {
			if errors.Is(err, context.Canceled) {
				return nil
			}
			return err
		}

		if ctx.Err() != nil {
			return nil
		}
	}
}

func (c *JudgeResultConsumer) Close() error {
	if c.group == nil {
		return nil
	}
	return c.group.Close()
}

type judgeResultDLT interface {
	Publish(context.Context, *sarama.ConsumerMessage, string, int) error
}

type judgeResultHandler struct {
	onReady      func()
	useCase      inbound.ApplyJudgeResultUseCase
	dltPublisher judgeResultDLT
	maxRetries   int
	logger       *zap.Logger
}

func (h *judgeResultHandler) Setup(_ sarama.ConsumerGroupSession) error {
	if h.onReady != nil {
		h.onReady()
	}
	return nil
}
func (h *judgeResultHandler) Cleanup(_ sarama.ConsumerGroupSession) error { return nil }

func (h *judgeResultHandler) ConsumeClaim(session sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	for msg := range claim.Messages() {
		select {
		case <-session.Context().Done():
			return nil
		default:
			if err := h.handleMessage(session, msg); err != nil {
				// Marking a later message would acknowledge this failed offset too.
				return err
			}
		}
	}
	return nil
}

func (h *judgeResultHandler) handleMessage(session sarama.ConsumerGroupSession, msg *sarama.ConsumerMessage) error {
	var payload pkgjudge.ResultMessage
	if err := json.Unmarshal(msg.Value, &payload); err != nil {
		h.logger.Error("invalid judge result message - forwarding to DLT", zap.Int64("offset", msg.Offset), zap.Error(err))
		if err := h.sendToDLT(session.Context(), msg, err.Error(), 0); err != nil {
			return err
		}
		session.MarkMessage(msg, "invalid_payload_dlt")
		return nil
	}

	ctx := pkgjudge.AttemptContext(session.Context(), payload.CorrelationID, payload.AttemptID)
	log := logger.FromAttempt(ctx, h.logger, payload.AttemptID).With(zap.String("topic", msg.Topic), zap.Int32("partition", msg.Partition), zap.Int64("offset", msg.Offset))
	if id, _ := requestctx.Correlation(ctx); id == "" {
		log.Warn("Durable correlation unavailable", zap.String("error_type", "invalid_metadata"))
	}

	var lastErr error
	for attempt := 1; attempt <= h.maxRetries; attempt++ {
		lastErr = h.useCase.Execute(ctx, payload)
		if lastErr == nil {
			session.MarkMessage(msg, "processed")
			return nil
		}

		if isNonRetryableJudgeResultError(lastErr) {
			log.Warn(
				"non-retryable judge result message - forwarding to DLT",
				zap.Int64("submission_id", payload.SubmissionID),
				zap.String("attempt_id", payload.AttemptID),
				zap.Error(lastErr),
			)
			if err := h.sendToDLT(session.Context(), msg, lastErr.Error(), attempt-1); err != nil {
				return err
			}
			session.MarkMessage(msg, "non_retryable_dlt")
			return nil
		}

		if session.Context().Err() != nil {
			log.Warn("context cancelled during judge result retry, not committing offset", zap.Int64("submission_id", payload.SubmissionID))
			return nil
		}

		log.Warn(
			"judge result processing failed, retrying",
			zap.Int64("submission_id", payload.SubmissionID),
			zap.String("attempt_id", payload.AttemptID),
			zap.Int("retry_count", attempt),
			zap.Int("max_retries", h.maxRetries),
			zap.Error(lastErr),
		)

		if attempt < h.maxRetries {
			backoff := defaultResultRetryBaseWait * time.Duration(1<<(attempt-1))
			select {
			case <-time.After(backoff):
			case <-session.Context().Done():
				return nil
			}
		}
	}

	log.Error(
		"judge result exceeded max retries - forwarding to DLT",
		zap.Int64("submission_id", payload.SubmissionID),
		zap.String("attempt_id", payload.AttemptID),
		zap.Int("max_retries", h.maxRetries),
		zap.Error(lastErr),
	)
	if err := h.sendToDLT(session.Context(), msg, lastErr.Error(), h.maxRetries); err != nil {
		return err
	}
	session.MarkMessage(msg, "dlt_forwarded")
	return nil
}

func (h *judgeResultHandler) sendToDLT(ctx context.Context, msg *sarama.ConsumerMessage, errMsg string, retryCount int) error {
	if h.dltPublisher == nil {
		return errors.New("judge result DLT publisher not configured")
	}
	if err := h.dltPublisher.Publish(ctx, msg, errMsg, retryCount); err != nil {
		h.logger.Error("judge result DLT publish failed; stopping partition consumption", zap.Int64("offset", msg.Offset), zap.Error(err))
		return err
	}
	return nil
}

func isNonRetryableJudgeResultError(err error) bool {
	return errors.Is(err, domain.ErrInvalidJudgeResult) ||
		errors.Is(err, domain.ErrInvalidSubmissionStatus) ||
		errors.Is(err, domain.ErrSubmissionNotFound)
}

func (c *JudgeResultConsumer) Ready() <-chan struct{} { return c.ready }
