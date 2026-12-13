//go:build linux

package kafka

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go-judge-system/pkg/config"
	"go-judge-system/pkg/outbox"

	"github.com/IBM/sarama"
	"go.uber.org/zap"
)

// This test joins Codex15's existing disposable, pinned Kafka rehearsal. It
// deliberately has no broker provisioning or native-environment fallback.
func TestNativeAuthenticatedKafkaProfile(t *testing.T) {
	brokers := os.Getenv("ASTRACODE_KAFKA_FIXTURE_BROKERS")
	if brokers == "" {
		t.Skip("requires the existing test-kafka-auth-profile.sh disposable fixture")
	}
	profile := func(identity, group string) config.KafkaConfig {
		return config.KafkaConfig{Brokers: brokers, ConsumerGroup: group, TLS: config.KafkaTLSConfig{
			Enabled: true, CAFile: os.Getenv("ASTRACODE_KAFKA_FIXTURE_CA_FILE"),
			CertFile:   filepath.Join(os.Getenv("ASTRACODE_KAFKA_FIXTURE_CLIENTS"), identity, "tls.crt"),
			KeyFile:    filepath.Join(os.Getenv("ASTRACODE_KAFKA_FIXTURE_CLIENTS"), identity, "tls.key"),
			ServerName: os.Getenv("ASTRACODE_KAFKA_FIXTURE_SERVER_NAME"),
		}}
	}
	producer := func(identity string) sarama.SyncProducer {
		p, err := NewSyncProducer(profile(identity, ""), zap.NewNop())
		if err != nil {
			t.Fatalf("%s authenticated producer: %v", identity, err)
		}
		t.Cleanup(func() {
			if err := p.Close(); err != nil {
				t.Errorf("%s producer cleanup: %v", identity, err)
			}
		})
		return p
	}
	key := []byte(fmt.Sprintf("go-profile-fixture-%d", time.Now().UnixNano()))
	publish := func(p sarama.SyncProducer, topic string, value []byte) {
		if _, _, err := p.SendMessage(&sarama.ProducerMessage{Topic: topic, Key: sarama.ByteEncoder(key), Value: sarama.ByteEncoder(value)}); err != nil {
			t.Fatalf("authenticated publication to %s: %v", topic, err)
		}
	}

	submission, judge := producer("submission"), producer("judge")
	publish(submission, "judge.submission.jobs", []byte("go-job"))
	consumeFixtureRecord(t, profile("judge", "judge-worker-v1"), "judge.submission.jobs", key, []byte("go-job"))
	publish(judge, "judge.submission.results", []byte("go-result"))
	consumeFixtureRecord(t, profile("submission", "submission-service-v1"), "judge.submission.results", key, []byte("go-result"))
	publish(judge, "judge.submission.jobs.dlt", []byte("go-judge-dlt"))
	publish(submission, "judge.submission.jobs.dlt", []byte("go-submission-dlt"))
	t.Log("actual shared idempotent producers and named Judge/Submission consumer groups passed")

	// Apply only the shared transport to the existing Outbox transport. Neither
	// the relay, its subprocess boundary nor durable persistence is replaced.
	options := newBaseSaramaConfig()
	if err := ConfigureTransport(options, profile("problem", "")); err != nil {
		t.Fatal(err)
	}
	sender, err := outbox.NewSaramaTransport(parseBrokers(brokers), options)
	if err != nil {
		t.Fatal("authenticated existing Outbox transport:", err)
	}
	_, sendErr := sender.Send(outbox.Record{Input: outbox.Input{Destination: "astracode.problem.events", Key: string(key), Payload: []byte("go-moderation-transport")}})
	closeErr := sender.Close()
	if sendErr != nil || closeErr != nil {
		t.Fatalf("existing Outbox send/close failed: %v / %v", sendErr, closeErr)
	}
	consumeFixtureRecord(t, profile("notification", "notification-moderation-v1"), "astracode.problem.events", key, []byte("go-moderation-transport"))

	_, _, err = judge.SendMessage(&sarama.ProducerMessage{Topic: "astracode.problem.events", Key: sarama.ByteEncoder(key), Value: sarama.StringEncoder("must-be-denied")})
	if !errors.Is(err, sarama.ErrTopicAuthorizationFailed) {
		t.Fatalf("Judge moderation publication must have topic authorization denial: %v", err)
	}
	// Isolate the broker denial from Sarama's nested metadata/coordinator and
	// rebalance retry loops. Positive named-group paths above use the unchanged
	// production factory; only this disposable negative probe disables retries.
	options = newBaseSaramaConfig()
	if err := ConfigureTransport(options, profile("notification", "unapproved-group")); err != nil {
		t.Fatal(err)
	}
	options.Metadata.Retry.Max = 0
	options.Consumer.Group.Rebalance.Retry.Max = 0
	wrongGroup, err := sarama.NewConsumerGroup(parseBrokers(brokers), "unapproved-group", options)
	if err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		err = wrongGroup.Consume(ctx, []string{"astracode.problem.events"}, fixtureRecordHandler{})
		cancel()
		if closeErr := wrongGroup.Close(); closeErr != nil {
			t.Fatal(closeErr)
		}
	}
	if !errors.Is(err, sarama.ErrGroupAuthorizationFailed) {
		t.Fatalf("Notification wrong-group access must be denied: %v", err)
	}
	options = newBaseSaramaConfig()
	if err := ConfigureTransport(options, profile("unprivileged", "")); err != nil {
		t.Fatal(err)
	}
	reader, err := sarama.NewConsumer(parseBrokers(brokers), options)
	if err == nil {
		var partition sarama.PartitionConsumer
		partition, err = reader.ConsumePartition("astracode.problem.events", 0, sarama.OffsetOldest)
		if partition != nil {
			partition.Close()
		}
		reader.Close()
	}
	if !errors.Is(err, sarama.ErrTopicAuthorizationFailed) {
		t.Fatalf("unprivileged moderation read must have topic authorization denial: %v", err)
	}

	// Only the disposable fixture administrator initializes previously unused
	// partitions of this synthetic group. The production observer then reads
	// using the workload's own identity and must leave all offsets unchanged.
	options = newBaseSaramaConfig()
	if err := ConfigureTransport(options, profile("admin", "")); err != nil {
		t.Fatal(err)
	}
	client, err := sarama.NewClient(parseBrokers(brokers), options)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	topic, group := "judge.submission.results", "submission-service-v1"
	parts, err := client.Partitions(topic)
	if err != nil {
		t.Fatal(err)
	}
	request := &sarama.OffsetCommitRequest{Version: 2, ConsumerGroup: group, ConsumerGroupGeneration: sarama.GroupGenerationUndefined, RetentionTime: -1}
	for _, part := range parts {
		end, err := client.GetOffset(topic, part, sarama.OffsetNewest)
		if err != nil {
			t.Fatal(err)
		}
		request.AddBlock(topic, part, end, 0, "")
	}
	coordinator, err := client.Coordinator(group)
	if err != nil {
		t.Fatal(err)
	}
	committed, err := coordinator.CommitOffset(request)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range parts {
		if committed.Errors[topic][part] != sarama.ErrNoError {
			t.Fatal("fixture offset initialization failed")
		}
	}
	admin, err := sarama.NewClusterAdminFromClient(client)
	if err != nil {
		t.Fatal(err)
	}
	before, err := admin.ListConsumerGroupOffsets(group, map[string][]int32{topic: parts})
	if err != nil || before.Err != sarama.ErrNoError {
		t.Fatalf("fixture offset read: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	sample, err := ReadOwnLag(ctx, profile("submission", group), topic)
	cancel()
	if err != nil || sample.Lag != 0 || sample.Group != group || sample.Topic != topic {
		t.Fatalf("authenticated own-lag observation: %+v / %v", sample, err)
	}
	after, err := admin.ListConsumerGroupOffsets(group, map[string][]int32{topic: parts})
	if err != nil || after.Err != sarama.ErrNoError {
		t.Fatalf("fixture final offset read: %v", err)
	}
	for _, part := range parts {
		if before.GetBlock(topic, part).Offset != after.GetBlock(topic, part).Offset {
			t.Fatal("own-lag observer mutated committed position")
		}
	}
	t.Log("existing Outbox transport, Notification group, topic/group denial and read-only own-lag passed")
}

type fixtureRecordHandler struct {
	key, value []byte
	cancel     context.CancelFunc
	matched    chan struct{}
}

func (fixtureRecordHandler) Setup(sarama.ConsumerGroupSession) error   { return nil }
func (fixtureRecordHandler) Cleanup(sarama.ConsumerGroupSession) error { return nil }
func (h fixtureRecordHandler) ConsumeClaim(session sarama.ConsumerGroupSession, claim sarama.ConsumerGroupClaim) error {
	for {
		select {
		case <-session.Context().Done():
			return nil
		case message, ok := <-claim.Messages():
			if !ok {
				return nil
			}
			session.MarkMessage(message, "")
			if bytes.Equal(message.Key, h.key) && bytes.Equal(message.Value, h.value) {
				session.Commit()
				close(h.matched)
				h.cancel()
				return nil
			}
		}
	}
}

func consumeFixtureRecord(t *testing.T, cfg config.KafkaConfig, topic string, key, value []byte) {
	t.Helper()
	group, err := NewConsumerGroup(cfg, zap.NewNop())
	if err != nil {
		t.Fatal("authenticated named group:", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 7*time.Second)
	defer cancel()
	matched := make(chan struct{})
	err = group.Consume(ctx, []string{topic}, fixtureRecordHandler{key: key, value: value, cancel: cancel, matched: matched})
	closeErr := group.Close()
	if err != nil || closeErr != nil {
		t.Fatalf("authenticated group consume/cleanup: %v / %v", err, closeErr)
	}
	select {
	case <-matched:
	default:
		t.Fatalf("%s did not consume the exact new fixture record", cfg.ConsumerGroup)
	}
}
