package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/IBM/sarama"
	"github.com/google/uuid"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/kafka"
	shared "go-judge-system/pkg/outbox"
	outboxpg "go-judge-system/pkg/outbox/postgres"
	"go-judge-system/pkg/rbac"
	producer "go-judge-system/services/problem/internal/adapter/outbound/outbox"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// The combined supervisor must enroll both marked disposable fixtures and the
// exact Problem executable. This test provisions nothing and uses synthetic
// admission/precheck setup, followed by the real owning Claim and Decide use cases.
func TestReviewLifecycleSQLAuthenticatedBroker(t *testing.T) {
	if os.Getenv("ASTRACODE_REVIEW_KAFKA_COMBINED") != "1" {
		t.Skip("requires exact-source enrollment of the owning SQL and Kafka fixtures")
	}
	executable := os.Getenv("ASTRACODE_REVIEW_FIXTURE_PROBLEM_BINARY")
	if os.Getenv("ASTRACODE_REVIEW_LIFECYCLE_SQL") != "1" ||
		os.Getenv("ASTRACODE_KAFKA_FIXTURE_BROKERS") != "localhost:9092" ||
		os.Getenv("ASTRACODE_KAFKA_FIXTURE_SERVER_NAME") != "localhost" ||
		os.Getenv("ASTRACODE_KAFKA_FIXTURE_CA_FILE") != "/fixture/clients/ca.crt" ||
		os.Getenv("ASTRACODE_KAFKA_FIXTURE_CLIENTS") != "/fixture/clients" ||
		!filepath.IsAbs(executable) {
		t.Fatal("combined fixture binding unavailable")
	}

	db := reviewPublicationSQLDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	var empty bool
	if err := db.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT 1 FROM public.outbox_publications)`).Scan(&empty); err != nil || !empty {
		t.Fatal("combined check requires a fresh owning Outbox")
	}
	fixture := newPublicationSQLCase(t, db)
	unit, publications := fixture.submitCommitted(t)
	if _, err := unit.Execute(ctx, fixture.commandFor("complete-precheck", fixture.author), func(ctx context.Context, _ outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
		return fixture.precheck(ctx, publications, uuid.NewString(), false)
	}); err != nil {
		t.Fatal("pending review fixture failed")
	}

	moderation := community.NewModeration(NewCommunityReviewLookup(db), unit, publications, time.Now)
	staff := community.Actor{ID: uuid.NewString(), Role: rbac.RoleModerator}
	if _, err := moderation.Claim(ctx, staff, uuid.NewString(), fixture.review); err != nil {
		t.Fatal("owning moderation claim failed")
	}
	comment := "Disposable fixture revision request"
	decision := reviewlifecycle.Decision{ID: uuid.NewString(), Type: "changes_requested", Comment: &comment}
	command := uuid.NewString()
	for i := 0; i < 2; i++ {
		result, err := moderation.Decide(ctx, staff, command, fixture.review, decision)
		if err != nil || result.ID != decision.ID {
			t.Fatal("owning moderation decision or command replay failed")
		}
	}
	fixture.assertCounts(t, 4, 4, "decided")
	before := fixture.snapshot(t)

	registry, err := producer.Registry()
	if err != nil {
		t.Fatal(err)
	}
	store, err := outboxpg.New(db, registry)
	if err != nil {
		t.Fatal(err)
	}
	profile := reviewFixtureBrokerProfile("problem")
	run := func(ctx context.Context, profile config.KafkaConfig, count int) (err error) {
		sender := newReviewFixtureSender(t, executable, profile)
		defer func() {
			cleanup, cancel := context.WithTimeout(context.Background(), shared.DefaultPolicy().CleanupTimeout)
			defer cancel()
			err = errors.Join(err, sender.Close(cleanup))
		}()
		runner, err := shared.NewRunner(store, sender, shared.WallClock{}, shared.DefaultPolicy(), uuid.NewString())
		if err != nil {
			return err
		}
		for range count {
			if err := runner.Once(ctx); err != nil {
				return err
			}
		}
		return checkReviewSenderReaped(sender, count)
	}

	// Drain the predecessor records so the controlled fault applies to Decide.
	if err := run(ctx, profile, 3); err != nil {
		t.Fatal("fixture predecessors did not publish")
	}
	stalledProfile := profile
	stallAddress, dispatched := reviewBrokerHandshakeStall(t)
	stalledProfile.Brokers = stallAddress
	stopped, stop := context.WithCancel(ctx)
	defer stop()
	result := make(chan error, 1)
	go func() { result <- run(stopped, stalledProfile, 1) }()
	select {
	case <-dispatched:
		stop()
	case err := <-result:
		t.Fatalf("sender exited before the stalled TLS dispatch: %v", err)
	case <-ctx.Done():
		t.Fatal("no supervised TLS dispatch reached the stall")
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("canceled sender did not reconcile and reap: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("canceled dispatch did not finish before deadline")
	}

	var decisionPublication string
	var retryAt time.Time
	err = db.QueryRowContext(ctx, `SELECT p.id::text,p.next_attempt_at
 FROM public.outbox_publications p
 JOIN public.review_publication_facts j ON p.id=j.publication_id AND p.payload=j.payload
 WHERE j.review_id=$1 AND j.occurrence_id=$2 AND j.full_type=$3
 AND p.state='RETRY_WAIT' AND p.reason='uncertain' AND p.uncertain_count=1
 AND p.dispatch_count=1 AND p.outcome_generation=p.dispatch_generation
 AND p.partition IS NULL AND p.broker_offset IS NULL`, fixture.review, decision.ID, producer.Decided).Scan(&decisionPublication, &retryAt)
	if err != nil {
		t.Fatal("interrupted decision lacks a durable uncertain outcome")
	}

	// Wait for the existing retry timestamp; do not rewrite policy or fence state.
	var waitSeconds float64
	if err := db.QueryRowContext(ctx, `SELECT GREATEST(0,EXTRACT(EPOCH FROM ($1::timestamptz-clock_timestamp())))::float8`, retryAt).Scan(&waitSeconds); err != nil {
		t.Fatal("decision retry timestamp unavailable")
	}
	retryTimer := time.NewTimer(time.Duration(waitSeconds * float64(time.Second)))
	defer retryTimer.Stop()
	select {
	case <-retryTimer.C:
	case <-ctx.Done():
		t.Fatal("decision retry was not due before deadline")
	}
	if err := run(ctx, profile, 1); err != nil {
		t.Fatal("restarted fixture runner did not publish")
	}
	if !samePublicationSnapshot(before, fixture.snapshot(t)) {
		t.Fatal("runner changed the immutable publication")
	}

	var eventID, publicationID string
	var partition int32
	var offset int64
	var payload []byte
	err = db.QueryRowContext(ctx, `SELECT j.event_id::text,j.publication_id::text,j.payload,p.partition,p.broker_offset
  FROM public.review_publication_facts j
  JOIN public.outbox_publications p ON p.id=j.publication_id AND p.payload=j.payload
  WHERE j.review_id=$1 AND j.occurrence_id=$2 AND j.full_type=$3 AND p.state='PUBLISHED' AND p.dispatch_count=2 AND p.uncertain_count=1`,
		fixture.review, decision.ID, producer.Decided).Scan(&eventID, &publicationID, &payload, &partition, &offset)
	if err != nil {
		t.Fatal("owning journal and broker acknowledgement unavailable")
	}
	if publicationID != decisionPublication {
		t.Fatal("retry changed publication identity")
	}
	assertReviewFixtureBrokerRecord(t, ctx, fixture.quiz, partition, offset, payload)
	witness, err := json.Marshal(struct {
		EventID     string `json:"event_id"`
		RecipientID string `json:"recipient_id"`
		Subject     string `json:"subject"`
		Partition   int32  `json:"partition"`
		Offset      int64  `json:"offset"`
		Digest      string `json:"sha256"`
	}{eventID, fixture.author, fixture.quiz, partition, offset, fmt.Sprintf("%x", sha256.Sum256(payload))})
	if err != nil {
		t.Fatal("failed to encode the verified committed-witness receipt")
	}
	t.Logf("review=%s decision=%s publication=%s", fixture.review, decision.ID, publicationID)
	// The existing combined supervisor seals this single fixture-only record
	// as committed-moderation.json for the owning Notification replay check.
	t.Logf("COMMITTED_MODERATION_WITNESS=%s", witness)
}

func newReviewFixtureSender(t *testing.T, executable string, profile config.KafkaConfig) *shared.ProcessSender {
	t.Helper()
	frame, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	policy := shared.DefaultPolicy()
	sender, err := shared.NewProcessSender(shared.ProcessConfig{
		Path: executable, Args: []string{"--moderation-outbox-sender"}, Capacity: policy.Capacity,
		MaxFrame: 1 << 20, Deadline: policy.SendTimeout, Cleanup: policy.CleanupTimeout, Configuration: frame,
	})
	if err != nil {
		t.Fatal(err)
	}
	return sender
}

func checkReviewSenderReaped(sender *shared.ProcessSender, count int) error {
	stats := sender.Stats()
	if stats.Starts != uint64(count) || stats.Reaped != uint64(count) || sender.Active() != 0 {
		return errors.New("supervised fixture children did not finish and reap")
	}
	return nil
}

// This stands in for a broker stalled before its TLS response. No TLS response,
// Kafka record or acknowledgement is sent. A parsed ClientHello establishes
// that the real helper started a network dispatch, independent of scheduling.
func reviewBrokerHandshakeStall(t *testing.T) (string, <-chan struct{}) {
	t.Helper()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	hello, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		server := tls.Server(conn, &tls.Config{
			MinVersion: tls.VersionTLS12,
			GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
				close(hello)
				<-ctx.Done()
				return nil, ctx.Err()
			},
		})
		_ = server.HandshakeContext(ctx)
	}()
	t.Cleanup(func() {
		stop()
		_ = listener.Close()
		<-done
	})
	return listener.Addr().String(), hello
}

func reviewFixtureBrokerProfile(identity string) config.KafkaConfig {
	root := filepath.Join("/fixture/clients", identity)
	return config.KafkaConfig{Brokers: "localhost:9092", TLS: config.KafkaTLSConfig{
		Enabled: true, CAFile: "/fixture/clients/ca.crt", CertFile: filepath.Join(root, "tls.crt"),
		KeyFile: filepath.Join(root, "tls.key"), ServerName: "localhost",
	}}
}

// Reads the acknowledged offset with the existing fixture reader identity.
// Run this before the #177 Inbox replay check, with no group offset changes.
func assertReviewFixtureBrokerRecord(t *testing.T, ctx context.Context, key string, partition int32, offset int64, payload []byte) {
	t.Helper()
	profile := reviewFixtureBrokerProfile("notification")
	options := sarama.NewConfig()
	options.Version = sarama.V3_7_0_0
	options.Net.DialTimeout = 3 * time.Second
	options.Net.ReadTimeout = 3 * time.Second
	options.Net.WriteTimeout = 3 * time.Second
	options.Consumer.Return.Errors = true
	if err := kafka.ConfigureTransport(options, profile); err != nil {
		t.Fatal("fixture reader TLS failed")
	}
	consumer, err := sarama.NewConsumer([]string{profile.Brokers}, options)
	if err != nil {
		t.Fatal("fixture reader connection failed")
	}
	defer consumer.Close()
	reader, err := consumer.ConsumePartition(producer.Topic, partition, offset)
	if err != nil {
		t.Fatal("acknowledged partition is unavailable")
	}
	defer reader.Close()
	select {
	case record := <-reader.Messages():
		if record == nil || record.Offset != offset || !bytes.Equal(record.Key, []byte(key)) || !bytes.Equal(record.Value, payload) {
			t.Fatal("broker bytes or position differ from committed owning journal")
		}
	case <-reader.Errors():
		t.Fatal("authenticated fixture read failed")
	case <-ctx.Done():
		t.Fatal("broker fixture read deadline")
	}
}
