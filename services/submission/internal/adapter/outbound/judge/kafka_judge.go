package judge

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"go-judge-system/pkg/config"
	pkgjudge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/requestctx"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"go-judge-system/services/submission/internal/domain/entity"
)

type outboxJudgePublisher struct {
	outboxRepo outbound.OutboxRepository
	topic      string
}

func NewOutboxJudgePublisher(outboxRepo outbound.OutboxRepository, kafkaCfg config.KafkaConfig) outbound.JudgePublisher {
	topic := kafkaCfg.JobTopic
	if topic == "" {
		topic = "judge.submission.jobs"
	}

	return &outboxJudgePublisher{
		outboxRepo: outboxRepo,
		topic:      topic,
	}
}

func (p *outboxJudgePublisher) Publish(
	ctx context.Context,
	job pkgjudge.JobMessage,
) error {
	if strings.TrimSpace(job.AttemptID) == "" {
		return fmt.Errorf("publish judge job: attempt ID is required")
	}

	id, _ := requestctx.Correlation(ctx)
	if id == "" {
		id = job.CorrelationID
	}
	job.CorrelationID = pkgjudge.CorrelationID(pkgjudge.AttemptContext(ctx, id, job.AttemptID), job.AttemptID)
	value, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("marshal judge job payload: %w", err)
	}

	outboxMsg := &entity.OutboxMessage{
		AggregateID: job.SubmissionID,
		Topic:       p.topic,
		Payload:     value,
		Status:      entity.OutboxStatusPending,
	}

	if err := p.outboxRepo.Create(ctx, outboxMsg); err != nil {
		return err
	}

	return nil
}
