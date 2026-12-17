package kafka

import (
	"context"
	"github.com/IBM/sarama"
	pkgjudge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/requestctx"
	"go.uber.org/zap"
	"testing"
)

type correlatedApply func(context.Context, pkgjudge.ResultMessage) error

func (f correlatedApply) Execute(ctx context.Context, result pkgjudge.ResultMessage) error {
	return f(ctx, result)
}
func TestResultConsumerToleratesOptionalMetadataAndRestoresFallback(t *testing.T) {
	const attempt = "22345678-1234-4234-8234-123456789abc"
	for _, value := range []string{"null", "17", "[]", "{}", `"bad"`} {
		calls := 0
		session := &fakeConsumerGroupSession{}
		h := &judgeResultHandler{maxRetries: 1, logger: zap.NewNop(), useCase: correlatedApply(func(ctx context.Context, result pkgjudge.ResultMessage) error {
			calls++
			id, source := requestctx.Correlation(ctx)
			if id != attempt || source != "legacy_attempt" || result.SubmissionID != 1 {
				t.Fatal(id, source)
			}
			return nil
		})}
		raw := []byte(`{"submission_id":1,"attempt_id":"` + attempt + `","correlation_id":` + value + `,"status":"ACCEPTED"}`)
		msg := &sarama.ConsumerMessage{Topic: "judge.submission.results", Offset: 12, Value: raw}
		h.handleMessage(session, msg)
		if calls != 1 || session.marked != msg || session.metadata != "processed" {
			t.Fatal("optional metadata altered offset/business result")
		}
	}
}
