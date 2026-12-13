package kafka

import (
	"context"
	"errors"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"go-judge-system/pkg/config"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

type groupFixture struct {
	sarama.ConsumerGroup
	errors  chan error
	consume func(context.Context, []string, sarama.ConsumerGroupHandler) error
	closed  atomic.Bool
}

func (g *groupFixture) Consume(ctx context.Context, topics []string, h sarama.ConsumerGroupHandler) error {
	return g.consume(ctx, topics, h)
}
func (g *groupFixture) Errors() <-chan error { return g.errors }
func (g *groupFixture) Close() error         { g.closed.Store(true); return nil }

type groupSession struct {
	sarama.ConsumerGroupSession
	ctx   context.Context
	marks chan int64
}

func (s groupSession) Context() context.Context                           { return s.ctx }
func (s groupSession) GenerationID() int32                                { return 1 }
func (s groupSession) MarkOffset(_ string, _ int32, next int64, _ string) { s.marks <- next }

type groupClaim struct {
	sarama.ConsumerGroupClaim
	records chan *sarama.ConsumerMessage
}

func (groupClaim) Topic() string                              { return ModerationTopic }
func (groupClaim) Partition() int32                           { return 0 }
func (c groupClaim) Messages() <-chan *sarama.ConsumerMessage { return c.records }

func groupConsumer(t *testing.T, store outbound.EffectUnitOfWork) *ModerationConsumer {
	t.Helper()
	decoder, err := base.NewDecoder(os.DirFS(testkit.EventAssets()))
	if err != nil {
		t.Fatal(err)
	}
	return NewModerationConsumer(decoder, store, testkit.NewClock(time.Now()))
}
func fixtureClaim(t *testing.T, count int) groupClaim {
	t.Helper()
	record := testkit.EventRecord(t, "moderation-quiz-rejected")
	records := make(chan *sarama.ConsumerMessage, count)
	for i := range count {
		records <- &sarama.ConsumerMessage{Topic: record.Topic, Partition: 0, Offset: int64(10 + i), Key: []byte(record.Key), Value: record.Value}
	}
	close(records)
	return groupClaim{records: records}
}

func TestModerationGroupReplayAndJoinedCancellation(t *testing.T) {
	store := testkit.NewTransactions()
	consumer := groupConsumer(t, store)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	marks := make(chan int64, 2)
	ready := make(chan struct{})
	group := &groupFixture{errors: make(chan error)}
	group.consume = func(ctx context.Context, topics []string, h sarama.ConsumerGroupHandler) error {
		if len(topics) != 1 || topics[0] != ModerationTopic {
			t.Error("wrong producer topic")
		}
		session := groupSession{ctx: ctx, marks: marks}
		if err := h.Setup(session); err != nil {
			return err
		}
		if err := h.ConsumeClaim(session, fixtureClaim(t, 2)); err != nil {
			return err
		}
		<-ctx.Done()
		return ctx.Err()
	}
	done := make(chan error, 1)
	go func() { done <- RunModerationGroup(ctx, group, consumer, ready) }()
	for _, want := range []int64{11, 12} {
		select {
		case got := <-marks:
			if got != want {
				t.Fatalf("marked %d want %d", got, want)
			}
		case <-ctx.Done():
			t.Fatal("missing durable mark")
		}
	}
	facts, effects, dispositions := store.Counts()
	if facts != 1 || effects != 1 || dispositions != 2 {
		t.Fatalf("replay counts %d/%d/%d", facts, effects, dispositions)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("consumer did not join shutdown")
	}
	if !group.closed.Load() {
		t.Fatal("group ownership leaked")
	}
	select {
	case <-ready:
	default:
		t.Fatal("group readiness missing")
	}
}

type failingGroupStore struct {
	failure error
	calls   atomic.Int32
}

func (s *failingGroupStore) ApplyFactOnce(context.Context, entity.Fact, []entity.Effect, entity.Disposition) (entity.CommitResult, error) {
	s.calls.Add(1)
	return entity.CommitResult{}, s.failure
}
func (s *failingGroupStore) RecordDisposition(context.Context, entity.Disposition) error {
	return s.failure
}
func TestModerationGroupRetriesUnavailableButHoldsConflict(t *testing.T) {
	for _, tc := range []struct {
		name     string
		failure  error
		attempts int32
	}{{"unavailable", domain.ErrUnavailable, 3}, {"conflict", domain.ErrConflict, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			store := &failingGroupStore{failure: tc.failure}
			consumer := groupConsumer(t, store)
			marks := make(chan int64, 4)
			group := &groupFixture{errors: make(chan error)}
			group.consume = func(ctx context.Context, _ []string, h sarama.ConsumerGroupHandler) error {
				session := groupSession{ctx: ctx, marks: marks}
				if err := h.Setup(session); err != nil {
					return err
				}
				_ = h.ConsumeClaim(session, fixtureClaim(t, 2))
				return nil // Sarama reports claim failures separately.
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			err := RunModerationGroup(ctx, group, consumer, make(chan struct{}))
			if !errors.Is(err, tc.failure) || store.calls.Load() != tc.attempts {
				t.Fatalf("err=%v attempts=%d", err, store.calls.Load())
			}
			if len(marks) != 0 {
				t.Fatal("unconfirmed position acknowledged")
			}
			if !group.closed.Load() {
				t.Fatal("failed group not closed")
			}
		})
	}
}
func TestModerationConflictCannotBeDowngraded(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := &moderationGroupHandler{cancel: cancel}
	h.fail(domain.ErrUnavailable)
	h.fail(domain.ErrConflict)
	h.fail(domain.ErrUnavailable)
	if !errors.Is(h.failure, domain.ErrConflict) || ctx.Err() == nil {
		t.Fatal("conflict hold lost")
	}
}
func TestModerationBrokerConfigurationRejectsMissingOrMalformedAddress(t *testing.T) {
	for _, raw := range []string{"", ",", "kafka", "http://kafka:9092", "kafka:9092,"} {
		group, err := OpenModerationGroup(context.Background(), config.KafkaConfig{Brokers: raw})
		if group != nil {
			group.Close()
		}
		if err == nil {
			t.Fatalf("bad broker accepted: %q", raw)
		}
	}
}

func TestModerationConstructionHonorsStartupDeadline(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := listener.Accept()
		if err == nil {
			accepted <- conn
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	group, err := OpenModerationGroup(ctx, config.KafkaConfig{Brokers: listener.Addr().String()})
	if group != nil {
		group.Close()
		t.Fatal("unresponsive broker accepted")
	}
	if !errors.Is(err, domain.ErrUnavailable) || time.Since(start) > time.Second {
		t.Fatalf("startup budget not honored: %v", err)
	}
	listener.Close()
	select {
	case conn := <-accepted:
		conn.Close()
	case <-time.After(time.Second):
		t.Fatal("broker connection not attempted")
	}
}

type canceledConflictStore struct {
	entered chan struct{}
	release <-chan struct{}
}

func (s canceledConflictStore) ApplyFactOnce(context.Context, entity.Fact, []entity.Effect, entity.Disposition) (entity.CommitResult, error) {
	close(s.entered)
	<-s.release
	return entity.CommitResult{}, domain.ErrConflict
}
func (s canceledConflictStore) RecordDisposition(context.Context, entity.Disposition) error {
	return domain.ErrConflict
}
func TestModerationCanceledSessionStillReportsDurableConflict(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	consumer := groupConsumer(t, canceledConflictStore{entered, release})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	h := &moderationGroupHandler{consumer: consumer, cancel: cancel}
	session := groupSession{ctx: ctx, marks: make(chan int64, 1)}
	result := make(chan error, 1)
	go func() { result <- h.ConsumeClaim(session, fixtureClaim(t, 1)) }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("transaction not entered")
	}
	cancel()
	close(release)
	select {
	case err := <-result:
		if !errors.Is(err, domain.ErrConflict) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("claim did not join")
	}
	if !errors.Is(h.failure, domain.ErrConflict) {
		t.Fatal("cancellation suppressed conflict hold")
	}
	if len(session.marks) != 0 {
		t.Fatal("canceled conflict acknowledged")
	}
}

func TestModerationGroupRejectsInvalidTLSProfile(t *testing.T) {
	for _, profile := range []config.KafkaTLSConfig{
		{Enabled: true},
		{Enabled: true, CAFile: "/missing/ca.crt", CertFile: "/missing/tls.crt", KeyFile: "/missing/tls.key", ServerName: "kafka.invalid"},
		{ServerName: "kafka.invalid"},
	} {
		group, err := OpenModerationGroup(t.Context(), config.KafkaConfig{Brokers: "kafka.invalid:9092", TLS: profile})
		if group != nil || !errors.Is(err, domain.ErrUnavailable) {
			t.Fatal("invalid moderation TLS configuration reached broker startup")
		}
	}
}
