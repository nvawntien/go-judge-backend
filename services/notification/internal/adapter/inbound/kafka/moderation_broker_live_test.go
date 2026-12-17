package kafka_test

import (
	"context"
	"errors"
	"net"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/google/uuid"
	sharedconfig "go-judge-system/pkg/config"

	"go-judge-system/services/notification/internal/adapter/inbound/kafka"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

func TestModerationKafkaRebalanceReplayAndHold(t *testing.T) {
	original := testkit.EventRecord(t, "moderation-quiz-rejected")
	address, config, admin := enrollModerationBroker(t, original.Topic)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()
	groupID := "notification-b06-" + uuid.NewString()

	conflict := replaceValue(t, original, `"quality"`, `"policy"`)
	later := testkit.EventRecord(t, "pre-check-quiz-failed")
	offsets := moderationBrokerPublish(t, address, config, original, conflict, later)

	// Exercise Kafka independently of the SQL fixture. Hold the first claim
	// after the storage double commits until a real group rebalance revokes it.
	store := testkit.NewTransactions()
	committed := make(chan int64, 1)
	first := newConsumer(t, &transactions{EffectUnitOfWork: store,
		apply: func(ctx context.Context, fact entity.Fact, effects []entity.Effect, d entity.Disposition) (entity.CommitResult, error) {
			result, err := store.ApplyFactOnce(ctx, fact, effects, d)
			if err != nil {
				return result, err
			}
			committed <- d.Position.Offset
			<-ctx.Done()
			return result, ctx.Err()
		},
	})
	firstExit := make(chan moderationBrokerClaim, 1)
	firstGroup := runModerationBrokerMember(t, ctx, address, groupID, original.Topic, config, first, firstExit, false)
	if got := awaitModerationBroker(t, ctx, committed, "first effect"); got != offsets[0] {
		t.Fatalf("first effect at offset %d, want %d", got, offsets[0])
	}

	type replay struct {
		offset int64
		exists bool
	}
	replayed := make(chan replay, 1)
	ackReplay := make(chan struct{})
	second := newConsumer(t, &transactions{EffectUnitOfWork: store,
		apply: func(ctx context.Context, fact entity.Fact, effects []entity.Effect, d entity.Disposition) (entity.CommitResult, error) {
			result, err := store.ApplyFactOnce(ctx, fact, effects, d)
			if err == nil && d.Position.Offset == offsets[0] {
				select {
				case replayed <- replay{d.Position.Offset, result.Existing}:
				case <-ctx.Done():
					return result, ctx.Err()
				}
				select {
				case <-ackReplay:
				case <-ctx.Done():
					return result, ctx.Err()
				}
			}
			return result, err
		},
	})
	secondExit := make(chan moderationBrokerClaim, 1)
	runModerationBrokerMember(t, ctx, address, groupID, original.Topic, config, second, secondExit, true)

	old := awaitModerationBroker(t, ctx, firstExit, "revoked claim")
	if !errors.Is(old.err, context.Canceled) {
		t.Fatalf("old claim ended without a rebalance cancellation: %v", old.err)
	}
	firstGroup()
	if got := awaitModerationBroker(t, ctx, replayed, "redelivered effect"); !got.exists || got.offset != offsets[0] {
		t.Fatalf("new member did not replay committed effect: %+v", got)
	}
	if at := moderationBrokerOffset(t, admin, groupID, original.Topic); at != -1 {
		t.Fatalf("revoked generation committed offset %d", at)
	}
	close(ackReplay)

	fresh := awaitModerationBroker(t, ctx, secondExit, "conflicting claim")
	if fresh.generation <= old.generation || !errors.Is(fresh.err, domain.ErrConflict) {
		t.Fatalf("new claim generation = %d after %d, error = %v", fresh.generation, old.generation, fresh.err)
	}
	if at := moderationBrokerOffset(t, admin, groupID, original.Topic); at != offsets[1] {
		t.Fatalf("broker committed offset %d, want the unresolved conflict offset %d", at, offsets[1])
	}
	assertCounts(t, store, 1, 1, 1)

	t.Run("production_runtime_binding", func(t *testing.T) {
		runtimeStore := testkit.NewTransactions()
		runtimeConsumer := newConsumer(t, runtimeStore)
		runtimeGroup, err := kafka.OpenModerationGroup(ctx, sharedconfig.KafkaConfig{Brokers: address})
		if err != nil {
			t.Fatal("production group construction failed")
		}
		ready := make(chan struct{})
		err = kafka.RunModerationGroup(ctx, runtimeGroup, runtimeConsumer, ready)
		if !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("runtime did not hold conflicting position: %v", err)
		}
		select {
		case <-ready:
		default:
			t.Fatal("production group never joined")
		}
		assertCounts(t, runtimeStore, 1, 1, 1)
		// A lagging committed frontier is replay-safe; advancing beyond the conflict is not.
		at := moderationBrokerOffset(t, admin, kafka.ModerationGroupID, original.Topic)
		if at > offsets[1] {
			t.Fatalf("runtime acknowledged past unresolved conflict: %d", at)
		}
	})
}

func enrollModerationBroker(t *testing.T, topic string) (string, *sarama.Config, sarama.ClusterAdmin) {
	t.Helper()
	portText := os.Getenv("NOTIFICATION_TEST_KAFKA_PORT")
	if portText == "" {
		t.Skip("registered owning Kafka fixture required")
	}
	port, err := strconv.Atoi(portText)
	cluster := os.Getenv("NOTIFICATION_TEST_KAFKA_CLUSTER_ID")
	if err != nil || port < 1 || port > 65535 || cluster == "" ||
		os.Getenv("NOTIFICATION_FIXTURE_ALLOW") != "1" || os.Getenv("NOTIFICATION_TEST_SOURCE") == "" ||
		os.Getenv("NOTIFICATION_RESOURCE_AUTH_REF") == "" {
		t.Fatal("invalid Kafka fixture enrollment")
	}
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	config := sarama.NewConfig()
	config.Version = sarama.V2_5_0_0
	config.Metadata.AllowAutoTopicCreation = false
	config.Net.DialTimeout, config.Net.WriteTimeout = 3*time.Second, 3*time.Second
	config.Net.ReadTimeout = 12 * time.Second // Allow a complete group rebalance on an open connection.
	config.Net.Proxy.Enable = true
	config.Net.Proxy.Dialer = moderationBrokerDialer{address: address}
	config.Consumer.Offsets.Initial = sarama.OffsetOldest
	config.Consumer.Offsets.AutoCommit.Enable = true
	config.Consumer.Group.Session.Timeout = 6 * time.Second
	config.Consumer.Group.Heartbeat.Interval = time.Second
	config.Consumer.Group.Rebalance.Timeout = 10 * time.Second
	config.Producer.Return.Successes = true
	config.Producer.RequiredAcks = sarama.WaitForAll
	config.Producer.Partitioner = sarama.NewManualPartitioner

	broker := sarama.NewBroker(address)
	if err := broker.Open(config); err != nil {
		t.Fatal("cannot connect to enrolled Kafka fixture")
	}
	response, err := broker.GetMetadata(&sarama.MetadataRequest{Version: 4, Topics: []string{topic}})
	_ = broker.Close()
	if err != nil || response == nil || response.ClusterID == nil || *response.ClusterID != cluster ||
		len(response.Brokers) != 1 || response.Brokers[0].Addr() != address ||
		len(response.Topics) != 1 || response.Topics[0].Err != sarama.ErrNoError ||
		len(response.Topics[0].Partitions) != 1 || response.Topics[0].Partitions[0].ID != 0 {
		t.Fatal("Kafka metadata did not identify the enrolled single-broker fixture and topic")
	}
	client, err := sarama.NewClient([]string{address}, config)
	if err != nil {
		t.Fatal("cannot open enrolled Kafka client")
	}
	t.Cleanup(func() { _ = client.Close() })
	oldest, firstErr := client.GetOffset(topic, 0, sarama.OffsetOldest)
	newest, lastErr := client.GetOffset(topic, 0, sarama.OffsetNewest)
	if firstErr != nil || lastErr != nil || oldest != 0 || newest != 0 {
		t.Fatal("Kafka test topic must be empty before the fixture writes")
	}
	admin, err := sarama.NewClusterAdminFromClient(client)
	if err != nil {
		t.Fatal("cannot open Kafka fixture offset inspection")
	}
	t.Cleanup(func() { _ = admin.Close() })
	return address, config, admin
}

// Metadata changes cannot redirect the fixture client away from the enrolled port.
type moderationBrokerDialer struct{ address string }

func (d moderationBrokerDialer) Dial(network, address string) (net.Conn, error) {
	if network != "tcp" || address != d.address {
		return nil, errors.New("unexpected address for Kafka fixture")
	}
	return net.DialTimeout(network, address, 3*time.Second)
}

func moderationBrokerPublish(t *testing.T, address string, config *sarama.Config, records ...base.Record) []int64 {
	t.Helper()
	producer, err := sarama.NewSyncProducer([]string{address}, config)
	if err != nil {
		t.Fatalf("fixture producer: %v", err)
	}
	defer producer.Close()
	offsets := make([]int64, 0, len(records))
	for i, record := range records {
		partition, offset, err := producer.SendMessage(&sarama.ProducerMessage{
			Topic: record.Topic, Partition: 0, Key: sarama.StringEncoder(record.Key), Value: sarama.ByteEncoder(record.Value),
		})
		if err != nil || partition != 0 || offset != int64(i) {
			t.Fatalf("publish fixture record %d at %d/%d: %v", i, partition, offset, err)
		}
		offsets = append(offsets, offset)
	}
	return offsets
}

type moderationBrokerClaim struct {
	generation int32
	err        error
}

// Bridge a real client claim to the feature's record port in this test only.
type moderationBrokerHandler struct {
	consumer      *kafka.ModerationConsumer
	exits         chan<- moderationBrokerClaim
	reportRevoked bool
	finished      atomic.Bool
}

func (*moderationBrokerHandler) Setup(sarama.ConsumerGroupSession) error   { return nil }
func (*moderationBrokerHandler) Cleanup(sarama.ConsumerGroupSession) error { return nil }

func (h *moderationBrokerHandler) ConsumeClaim(session sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	ctx, cancel := context.WithCancel(session.Context())
	records, done := make(chan base.Record), make(chan struct{})
	go func() {
		defer close(done)
		defer close(records)
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-claim.Messages():
				if !ok {
					return
				}
				record := base.Record{
					Position: entity.Position{Topic: msg.Topic, Partition: msg.Partition, Offset: msg.Offset},
					Key:      string(msg.Key), Value: msg.Value,
				}
				select {
				case <-ctx.Done():
					return
				case records <- record:
				}
			}
		}
	}()
	err := h.consumer.ConsumeClaim(session, claim.Topic(), claim.Partition(), records)
	cancel()
	<-done
	if errors.Is(err, domain.ErrConflict) {
		// Flush what the feature marked so the test can query Kafka immediately.
		session.Commit()
	}
	if h.reportRevoked || (err != nil && !errors.Is(err, context.Canceled)) {
		h.finished.Store(true)
		select {
		case h.exits <- moderationBrokerClaim{generation: session.GenerationID(), err: err}:
		default:
		}
	}
	return err
}

func runModerationBrokerMember(t *testing.T, parent context.Context, address, id, topic string, config *sarama.Config, consumer *kafka.ModerationConsumer, exits chan moderationBrokerClaim, rejoin bool) func() {
	t.Helper()
	group, err := sarama.NewConsumerGroup([]string{address}, id, config)
	if err != nil {
		t.Fatalf("fixture member: %v", err)
	}
	ctx, cancel := context.WithCancel(parent)
	done := make(chan struct{})
	stop := func() {
		cancel()
		<-done
		_ = group.Close()
	}
	t.Cleanup(stop)
	go func() {
		defer close(done)
		handler := &moderationBrokerHandler{consumer: consumer, exits: exits, reportRevoked: !rejoin}
		for {
			if err := group.Consume(ctx, []string{topic}, handler); err != nil {
				select {
				case exits <- moderationBrokerClaim{err: err}:
				default:
				}
				return
			}
			if !rejoin || ctx.Err() != nil || handler.finished.Load() {
				return
			}
		}
	}()
	return stop
}

func moderationBrokerOffset(t *testing.T, admin sarama.ClusterAdmin, group, topic string) int64 {
	t.Helper()
	response, err := admin.ListConsumerGroupOffsets(group, map[string][]int32{topic: {0}})
	if err != nil || response == nil || response.Err != sarama.ErrNoError {
		t.Fatalf("cannot inspect fixture offsets: %v", err)
	}
	block := response.GetBlock(topic, 0)
	if block == nil {
		return -1
	}
	if block.Err != sarama.ErrNoError {
		t.Fatalf("offset fetch failed: %v", block.Err)
	}
	return block.Offset
}

func awaitModerationBroker[T any](t *testing.T, ctx context.Context, values <-chan T, step string) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-ctx.Done():
		t.Fatalf("Kafka fixture timed out waiting for %s", step)
		var zero T
		return zero
	}
}
