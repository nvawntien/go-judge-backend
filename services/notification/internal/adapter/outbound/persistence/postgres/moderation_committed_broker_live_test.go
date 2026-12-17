package postgres

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/config"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

type committedBrokerEvent struct {
	EventID   uuid.UUID `json:"event_id"`
	Recipient uuid.UUID `json:"recipient_id"`
	Subject   string    `json:"subject"`
	Partition int32     `json:"partition"`
	Offset    int64     `json:"offset"`
	Digest    string    `json:"sha256"`
}

type moderationFixtureClock struct{}

func (moderationFixtureClock) Now() time.Time { return time.Now() }

// Holds acknowledgement only after the real transaction has returned success.
// Canceling the first group at that boundary forces Kafka to replay its record.
type committedBrokerStore struct {
	*ModerationStore
	expected committedBrokerEvent
	cancel   context.CancelFunc
	outcome  chan entity.CommitResult
}

// The real producer drains the successful pre-check before publishing the
// decision. Commit its receipt normally, without stopping the consumer.
func (w committedBrokerEvent) precedingPrecheck(f entity.Fact, effects []entity.Effect, d entity.Disposition) bool {
	return f.Source == "astracode/problem-service" && f.Type == "astracode.problem.pre-check-completed.v1" &&
		f.ID != uuid.Nil && f.ID != w.EventID && f.Subject == w.Subject && len(effects) == 0 &&
		d.Category == "completed" && d.Position.Topic == kafka.ModerationTopic && d.Position.Partition == w.Partition &&
		d.Position.Offset >= 0 && d.Position.Offset < w.Offset
}

func TestCommittedBrokerPrecheckBoundary(t *testing.T) {
	w := committedBrokerEvent{EventID: uuid.New(), Subject: uuid.NewString(), Offset: 3}
	f := entity.Fact{Source: "astracode/problem-service", Type: "astracode.problem.pre-check-completed.v1", ID: uuid.New(), Subject: w.Subject}
	d := entity.Disposition{Category: "completed", Position: entity.Position{Topic: kafka.ModerationTopic, Offset: 1}}
	if !w.precedingPrecheck(f, nil, d) || w.precedingPrecheck(f, []entity.Effect{{}}, d) {
		t.Fatal("only a no-effect predecessor may continue")
	}
	for _, mutate := range []func(*entity.Fact, *entity.Disposition){
		func(f *entity.Fact, d *entity.Disposition) { f.Subject = "other" },
		func(f *entity.Fact, d *entity.Disposition) { f.Type = "astracode.problem.moderation-decided.v1" },
		func(f *entity.Fact, d *entity.Disposition) { f.ID = w.EventID },
		func(f *entity.Fact, d *entity.Disposition) { d.Position.Partition++ },
		func(f *entity.Fact, d *entity.Disposition) { d.Position.Offset = w.Offset },
	} {
		changed, pos := f, d
		mutate(&changed, &pos)
		if w.precedingPrecheck(changed, nil, pos) {
			t.Fatal("accepted unrelated or out-of-order event")
		}
	}
}

func (s committedBrokerStore) ApplyFactOnce(ctx context.Context, fact entity.Fact, effects []entity.Effect, disposition entity.Disposition) (entity.CommitResult, error) {
	w := s.expected
	if w.precedingPrecheck(fact, effects, disposition) {
		return s.ModerationStore.ApplyFactOnce(ctx, fact, effects, disposition)
	}
	if fact.Source != "astracode/problem-service" || fact.Type != "astracode.problem.moderation-decided.v1" || fact.ID != w.EventID || fact.Subject != w.Subject || disposition.Position != (entity.Position{Topic: kafka.ModerationTopic, Partition: w.Partition, Offset: w.Offset}) ||
		hex.EncodeToString(disposition.Digest[:]) != w.Digest || len(effects) != 1 || effects[0].RecipientID != w.Recipient || effects[0].Kind != entity.ModerationChangesRequested {
		return entity.CommitResult{}, errors.New("unexpected moderation effect in isolated broker")
	}
	result, err := s.ModerationStore.ApplyFactOnce(ctx, fact, effects, disposition)
	if err == nil {
		s.outcome <- result
		s.cancel()
	}
	return result, err
}

// The supervisor supplies the producer's committed event identity, digest and
// acknowledged position. This test neither publishes nor resets broker offsets.
func TestCommittedModerationBrokerDurability(t *testing.T) {
	if os.Getenv("ASTRACODE_REVIEW_KAFKA_COMBINED") != "1" {
		t.Skip("combined owning PostgreSQL and Kafka enrollment required")
	}
	if os.Getenv("NOTIFICATION_TEST_PORT") == "" {
		t.Fatal("combined enrollment lacks Notification PostgreSQL")
	}
	raw, err := os.ReadFile("/fixture/committed-moderation.json")
	if err != nil {
		t.Fatal("producer witness missing")
	}
	var witness committedBrokerEvent
	if err := json.Unmarshal(raw, &witness); err != nil || witness.EventID == uuid.Nil || witness.Recipient == uuid.Nil ||
		witness.Subject == "" || witness.Partition < 0 || witness.Offset < 0 {
		t.Fatal("producer witness is invalid")
	}
	if digest, err := hex.DecodeString(witness.Digest); err != nil || len(digest) != 32 {
		t.Fatal("producer witness digest is invalid")
	}
	fixture, pool := invariantPool(t, false)
	ctx, cancel := context.WithTimeout(fixture, 60*time.Second)
	defer cancel()
	if err := VerifySchemaVersion(ctx, pool, DeliverySchemaVersion); err != nil {
		t.Fatal("Notification schema or fixture role mismatch")
	}
	decoder, err := base.NewDecoder(os.DirFS(testkit.EventAssets()))
	if err != nil {
		t.Fatal(err)
	}
	profile := config.KafkaConfig{Brokers: "localhost:9092", TLS: config.KafkaTLSConfig{
		Enabled: true, ServerName: "localhost", CAFile: "/fixture/clients/ca.crt",
		CertFile: "/fixture/clients/notification/tls.crt", KeyFile: "/fixture/clients/notification/tls.key",
	}}
	check := func(want int64) uuid.UUID {
		t.Helper()
		var inbox, events, effects, disposition, version int64
		var target uuid.UUID
		err := pool.QueryRow(ctx, `SELECT
		 (SELECT count(*) FROM inbox_items WHERE source='astracode/problem-service' AND event_id=$1),
		 (SELECT count(*) FROM event_receipts WHERE source='astracode/problem-service' AND event_id=$1),
		 (SELECT count(*) FROM effect_receipts WHERE source='astracode/problem-service' AND event_id=$1),
		 (SELECT count(*) FROM transport_dispositions WHERE topic=$3 AND partition=$4 AND offset_value=$5 AND category='completed' AND value_digest=decode($6,'hex')),
		 COALESCE((SELECT version FROM recipient_state WHERE recipient_id=$2),0)`,
			witness.EventID, witness.Recipient, kafka.ModerationTopic, witness.Partition, witness.Offset, witness.Digest).
			Scan(&inbox, &events, &effects, &disposition, &version)
		if err != nil || inbox != want || events != want || effects != want || disposition != want || version != want {
			t.Fatalf("durable state mismatch: inbox=%d events=%d effects=%d disposition=%d version=%d want=%d error=%v", inbox, events, effects, disposition, version, want, err)
		}
		if want == 1 {
			var predecessors, unexpected int
			if err := pool.QueryRow(ctx, `SELECT count(*),count(e.event_id)
 FROM event_receipts r LEFT JOIN effect_receipts e USING(source,event_id)
 WHERE r.source='astracode/problem-service' AND r.subject=$1 AND r.event_type='astracode.problem.pre-check-completed.v1'`, witness.Subject).Scan(&predecessors, &unexpected); err != nil || predecessors != 1 || unexpected != 0 {
				t.Fatal("successful pre-check must have one durable receipt and no effect")
			}

			if err := pool.QueryRow(ctx, `SELECT id FROM inbox_items WHERE source='astracode/problem-service' AND event_id=$1 AND recipient_id=$2`,
				witness.EventID, witness.Recipient).Scan(&target); err != nil {
				t.Fatal("committed Inbox item is not owned by the intended recipient")
			}
		}
		return target
	}
	check(0)
	var original uuid.UUID
	for _, replay := range []bool{false, true} {
		run, stop := context.WithCancel(ctx)
		group, err := kafka.OpenModerationGroup(run, profile)
		if err != nil {
			stop()
			t.Fatal("verified Kafka group unavailable")
		}
		outcomes := make(chan entity.CommitResult, 1)
		store := committedBrokerStore{NewModerationStore(pool), witness, stop, outcomes}
		err = kafka.RunModerationGroup(run, group, kafka.NewModerationConsumer(decoder, store, moderationFixtureClock{}), make(chan struct{}))
		stop()
		select {
		case got := <-outcomes:
			target := check(1)
			if target == uuid.Nil || got.Existing != replay || (replay && target != original) {
				t.Fatal("moderation replay changed the durable Inbox effect")
			}
			original = target
		default:
			t.Fatalf("committed moderation was not observed (replay=%t, error=%v)", replay, err)
		}
	}
}
