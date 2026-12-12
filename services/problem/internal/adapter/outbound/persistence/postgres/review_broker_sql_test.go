package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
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
	policy := shared.DefaultPolicy()
	frame, err := json.Marshal(reviewFixtureBrokerProfile("problem"))
	if err != nil {
		t.Fatal(err)
	}
	run := func(ctx context.Context, drain bool) (err error) {
		sender, err := shared.NewProcessSender(shared.ProcessConfig{
			Path: executable, Args: []string{"--moderation-outbox-sender"},
			Capacity: policy.Capacity, MaxFrame: 1 << 20, Deadline: policy.SendTimeout,
			Cleanup: policy.CleanupTimeout, Configuration: frame,
		})
		if err != nil {
			return err
		}
		defer func() {
			cleanup, cancel := context.WithTimeout(context.Background(), policy.CleanupTimeout)
			defer cancel()
			err = errors.Join(err, sender.Close(cleanup))
		}()
		runner, err := shared.NewRunner(store, sender, shared.WallClock{}, policy, uuid.NewString())
		if err != nil {
			return err
		}
		if !drain {
			return runner.Run(ctx)
		}
		// A fresh marked fixture has only this subject's four ordered publications.
		for range 4 {
			if err := runner.Once(ctx); err != nil {
				return err
			}
		}
		if stats := sender.Stats(); stats.Starts != 4 || stats.Reaped != 4 || sender.Active() != 0 {
			return errors.New("supervised fixture children did not finish and reap")
		}
		return nil
	}

	stopped, stop := context.WithCancel(ctx)
	stop()
	if err := run(stopped, false); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled runner did not stop cleanly")
	}
	if err := run(ctx, true); err != nil {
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
  WHERE j.review_id=$1 AND j.occurrence_id=$2 AND j.full_type=$3 AND p.state='PUBLISHED'`,
		fixture.review, decision.ID, producer.Decided).Scan(&eventID, &publicationID, &payload, &partition, &offset)
	if err != nil {
		t.Fatal("owning journal and broker acknowledgement unavailable")
	}
	assertReviewFixtureBrokerRecord(t, ctx, fixture.quiz, partition, offset, payload)
	t.Logf("review=%s decision=%s event=%s publication=%s partition=%d offset=%d sha256=%x",
		fixture.review, decision.ID, eventID, publicationID, partition, offset, sha256.Sum256(payload))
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
