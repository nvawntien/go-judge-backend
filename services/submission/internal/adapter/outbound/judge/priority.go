package judge

import (
	"context"
	"fmt"
	"strings"

	pkgjudge "go-judge-system/pkg/judge"
	"go-judge-system/services/submission/internal/application/port/outbound"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
)

type priorityOutboxJudgePublisher struct {
	repo                      outbound.OutboxRepository
	classifier                outbound.JudgeJobClassifier
	normalTopic, contestTopic string
}

// NewPriorityOutboxJudgePublisher keeps an empty Contest destination disabled.
// Consumers must be ready before configuring that destination. Normal defaults
// to the existing topic; identical or malformed destinations are rejected.
func NewPriorityOutboxJudgePublisher(repo outbound.OutboxRepository, classifier outbound.JudgeJobClassifier, normalTopic, contestTopic string) (outbound.JudgePublisher, error) {
	if normalTopic == "" {
		normalTopic = "judge.submission.jobs"
	}
	if repo == nil || classifier == nil || !validPriorityTopic(normalTopic) || (contestTopic != "" && !validPriorityTopic(contestTopic)) || normalTopic == contestTopic {
		return nil, fmt.Errorf("invalid priority judge publisher configuration")
	}
	return &priorityOutboxJudgePublisher{repo, classifier, normalTopic, contestTopic}, nil
}

func validPriorityTopic(topic string) bool {
	if len(topic) == 0 || len(topic) > 249 || topic == "." || topic == ".." {
		return false
	}
	for _, c := range topic {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("._-", c)) {
			return false
		}
	}
	return true
}

func (p *priorityOutboxJudgePublisher) Publish(ctx context.Context, job pkgjudge.JobMessage) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	contest, err := p.classifier.IsContestJob(ctx, job)
	if err != nil {
		return err
	}
	topic := p.normalTopic
	if contest {
		if p.contestTopic == "" {
			return op.ErrUnavailable
		}
		topic = p.contestTopic
	}
	// Reuse the existing encoder and single-record write unchanged. There is no
	// new payload field, identity rewrite, second publication or retry classifier.
	return (&outboxJudgePublisher{outboxRepo: p.repo, topic: topic}).Publish(ctx, job)
}
