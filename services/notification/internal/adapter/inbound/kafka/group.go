package kafka

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/IBM/sarama"
	"go-judge-system/pkg/config"
	sharedkafka "go-judge-system/pkg/kafka"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

const FollowTopic = "astracode.auth.events"
const DiscussionTopic = "astracode.discussion.events"
const ModerationTopic = "astracode.problem.events"
const ModerationGroupID = "notification-moderation-v1"

// OpenModerationGroup reuses the existing broker protocol/topology. Source/topic
// identity is additionally checked by the accepted decoder for every record.
func OpenModerationGroup(ctx context.Context, profile config.KafkaConfig) (sarama.ConsumerGroup, error) {
	return openGroup(ctx, profile, ModerationGroupID)
}

func OpenReminderGroup(ctx context.Context, profile config.KafkaConfig) (sarama.ConsumerGroup, error) {
	if !profile.TLS.Enabled {
		return nil, domain.ErrUnavailable
	}
	return openGroup(ctx, profile, ReminderGroupID)
}

func openGroup(ctx context.Context, profile config.KafkaConfig, groupID string) (sarama.ConsumerGroup, error) {
	if ctx.Err() != nil {
		return nil, domain.ErrUnavailable
	}
	var brokers []string
	for _, raw := range strings.Split(profile.Brokers, ",") {
		broker := strings.TrimSpace(raw)
		if broker == "" {
			return nil, domain.ErrUnavailable
		}
		if _, _, err := net.SplitHostPort(broker); err != nil {
			return nil, domain.ErrUnavailable
		}
		brokers = append(brokers, broker)
	}
	cfg := sarama.NewConfig()
	cfg.Version = sarama.V3_7_0_0
	cfg.ClientID = "notification-service"
	cfg.Net.DialTimeout = 2 * time.Second
	cfg.Net.ReadTimeout = 2 * time.Second
	cfg.Net.WriteTimeout = 2 * time.Second
	cfg.Metadata.Retry.Max = 1
	cfg.Metadata.Retry.Backoff = 250 * time.Millisecond
	cfg.ChannelBufferSize = 1
	cfg.Consumer.Return.Errors = true
	cfg.Consumer.Offsets.Initial = sarama.OffsetOldest
	cfg.Consumer.Offsets.Retry.Max = 1
	cfg.Consumer.Group.Rebalance.GroupStrategies = []sarama.BalanceStrategy{sarama.NewBalanceStrategyRoundRobin()}
	cfg.Consumer.Group.Rebalance.Timeout = 10 * time.Second
	cfg.Consumer.Group.Rebalance.Retry.Max = 1
	if sharedkafka.ConfigureTransport(cfg, profile) != nil || ctx.Err() != nil {
		return nil, domain.ErrUnavailable
	}
	type opened struct {
		group sarama.ConsumerGroup
		err   error
	}
	result := make(chan opened)
	go func() {
		group, err := sarama.NewConsumerGroup(brokers, groupID, cfg)
		select {
		case result <- opened{group, err}:
		case <-ctx.Done():
			if group != nil {
				_ = group.Close()
			}
		}
	}()
	select {
	case <-ctx.Done():
		return nil, domain.ErrUnavailable
	case got := <-result:
		if got.err != nil || ctx.Err() != nil {
			if got.group != nil {
				go func() { _ = got.group.Close() }()
			}
			return nil, domain.ErrUnavailable
		}
		return got.group, nil
	}

}

// RunModerationGroup owns the group until return. Rebalances rejoin normally;
// unavailable storage/transport gets at most three attempts. An identity/digest
// conflict holds the partition by exiting without acknowledging that position.
// Caller must cancel and join this function before releasing database resources.
func RunModerationGroup(ctx context.Context, group sarama.ConsumerGroup, consumer *ModerationConsumer, ready chan struct{}) error {
	if consumer == nil {
		return domain.ErrUnavailable
	}
	topics := []string{ModerationTopic}
	if consumer.audience != nil {
		topics = append(topics, DiscussionTopic)
	}
	if consumer.design {
		topics = append(topics, "astracode.learning.events")
	}
	if consumer.follow {
		topics = append(topics, FollowTopic)
	}
	return runGroup(ctx, group, topics, consumer.ConsumeClaim, ready)
}

func RunReminderGroup(ctx context.Context, group sarama.ConsumerGroup, consumer *ReminderConsumer, ready chan struct{}) error {
	if consumer == nil {
		return domain.ErrUnavailable
	}
	return runGroup(ctx, group, []string{ReminderTopic}, consumer.ConsumeClaim, ready)
}

func runGroup(ctx context.Context, group sarama.ConsumerGroup, topics []string,
	consume func(moderationSession, string, int32, <-chan base.Record) error, ready chan struct{},
) (err error) {
	if group == nil || ready == nil {
		return domain.ErrUnavailable
	}
	defer func() {
		if group.Close() != nil && err == nil {
			err = domain.ErrUnavailable
		}
	}()
	var once sync.Once
	failures := 0
	for ctx.Err() == nil {
		attempt, cancel := context.WithCancel(ctx)
		handler := &groupHandler{consume: consume, cancel: cancel, ready: ready, once: &once}
		drained := make(chan struct{})
		go func() {
			defer close(drained)
			select {
			case <-attempt.Done():
			case <-group.Errors():
				if attempt.Err() == nil {
					handler.fail(domain.ErrUnavailable)
				}
			}
		}()
		consumeErr := group.Consume(attempt, topics, handler)
		cancel()
		<-drained
		if ctx.Err() != nil {
			return ctx.Err()
		}
		handler.mu.Lock()
		err = handler.failure
		handler.mu.Unlock()
		claimFailed := err != nil
		if err == nil {
			err = consumeErr
		}
		if err == nil {
			continue
		} // normal rebalance, not a new retry allowance
		if claimFailed && !errors.Is(err, domain.ErrUnavailable) {
			return err
		}
		failures++
		if failures >= 3 {
			return domain.ErrUnavailable
		}
		timer := time.NewTimer(time.Duration(failures) * 250 * time.Millisecond)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
	return ctx.Err()
}

type groupHandler struct {
	consume func(moderationSession, string, int32, <-chan base.Record) error
	cancel  context.CancelFunc
	failure error
	mu      sync.Mutex
	ready   chan struct{}
	once    *sync.Once
}

func (h *groupHandler) Setup(sarama.ConsumerGroupSession) error {
	h.once.Do(func() { close(h.ready) })
	return nil
}
func (h *groupHandler) Cleanup(sarama.ConsumerGroupSession) error { return nil }
func (h *groupHandler) fail(err error) {
	h.mu.Lock()
	// A concurrent broker error must not downgrade a durable conflict hold.
	if h.failure == nil || (errors.Is(h.failure, domain.ErrUnavailable) && !errors.Is(err, domain.ErrUnavailable)) {
		h.failure = err
	}
	h.mu.Unlock()
	h.cancel()
}
func (h *groupHandler) ConsumeClaim(session sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	ctx, cancel := context.WithCancel(session.Context())
	records, done := make(chan base.Record), make(chan struct{})
	go func() {
		defer close(done)
		defer close(records)
		for {
			select {
			case <-ctx.Done():
				return
			case message, ok := <-claim.Messages():
				if !ok {
					return
				}
				if message == nil {
					h.fail(domain.ErrConflict)
					return
				}
				record := base.Record{Position: entity.Position{Topic: message.Topic, Partition: message.Partition, Offset: message.Offset}, Key: string(message.Key), Value: message.Value}
				select {
				case <-ctx.Done():
					return
				case records <- record:
				}
			}
		}
	}()
	err := h.consume(session, claim.Topic(), claim.Partition(), records)
	cancel()
	<-done
	if err != nil && (errors.Is(err, domain.ErrConflict) || session.Context().Err() == nil) {
		h.fail(err)
	}
	return err
}
