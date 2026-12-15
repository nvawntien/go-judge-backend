package kafka

import (
	"context"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"go-judge-system/pkg/config"
)

type referencePoolGroup struct {
	sarama.ConsumerGroup
	check func([]string, *judgeJobHandler)
}

func (g referencePoolGroup) Consume(_ context.Context, topics []string, h sarama.ConsumerGroupHandler) error {
	g.check(topics, h.(*judgeJobHandler))
	return context.Canceled
}

func TestReferencePollerSharesPracticeCapacityWithoutContest(t *testing.T) {
	t.Setenv("KAFKA_CONTEST_JOB_TOPIC", "")
	t.Setenv("WORKER_POOL_SIZE", "1")
	t.Setenv("CODING_REFERENCE_ENABLED", "true")
	var c *JudgeJobConsumer
	called := false
	group := referencePoolGroup{check: func(topics []string, h *judgeJobHandler) {
		called = true
		if len(topics) != 1 || topics[0] != "practice" || h.officialTopic != "" || c.SharedPool() == nil || h.pool != c.SharedPool() {
			t.Fatal("expected one shared normal lane")
		}
		if !c.SharedPool().Acquire(t.Context(), false) {
			t.Fatal("reference could not acquire slot")
		}
		ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
		defer cancel()
		if h.acquireJobSlot(ctx, "practice") {
			t.Fatal("practice bypassed reference capacity")
		}
		c.SharedPool().Release()
		if !h.acquireJobSlot(t.Context(), "practice") {
			t.Fatal("practice cannot resume")
		}
		h.releaseJobSlot()
	}}
	c = NewJudgeJobConsumer(group, config.KafkaConfig{JobTopic: "practice"}, nil, nil, nil)
	if err := c.Run(t.Context()); err != nil || !called {
		t.Fatalf("consume: %v", err)
	}
	t.Setenv("CODING_REFERENCE_ENABLED", "false")
	if NewJudgeJobConsumer(nil, config.KafkaConfig{}, nil, nil, nil).SharedPool() != nil {
		t.Fatal("legacy profile changed")
	}
}
