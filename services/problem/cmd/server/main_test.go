package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/IBM/sarama"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/outbox"
	"go-judge-system/pkg/schema"
)

type commandTestTransport struct {
	sent   outbox.Record
	closed bool
}

func (t *commandTestTransport) Send(record outbox.Record) (outbox.Ack, error) {
	t.sent = record
	return outbox.Ack{Partition: 1, Offset: 12}, nil
}
func (t *commandTestTransport) Close() error { t.closed = true; return nil }

func TestModerationCommandDispatchesPrivateFrameBeforeStartup(t *testing.T) {
	var input, output bytes.Buffer
	const topic = "astracode.problem.events"
	request := outbox.WireRequest{Publication: outbox.Record{Input: outbox.Input{Destination: topic, Key: "17", Payload: []byte("event bytes")}}, Configuration: json.RawMessage(`{"fixture":true}`)}
	if err := outbox.WriteFrame(&input, request, moderationFrameLimit); err != nil {
		t.Fatal(err)
	}
	transport := &commandTestTransport{}
	err := runCommand([]string{moderationSenderArg}, &input, &output, func(profile json.RawMessage) (outbox.Transport, error) {
		if !bytes.Equal(profile, request.Configuration) {
			t.Fatal("private frame changed")
		}
		return transport, nil
	}, func() error { t.Fatal("helper entered normal startup"); return nil })
	if err != nil {
		t.Fatal(err)
	}
	var result outbox.Result
	if err := outbox.ReadFrame(&output, &result, moderationFrameLimit); err != nil {
		t.Fatal(err)
	}
	if result.Outcome != outbox.Acknowledged || result.Ack.Offset != 12 || !transport.closed ||
		transport.sent.Input.Destination != topic || transport.sent.Input.Key != "17" ||
		!bytes.Equal(transport.sent.Input.Payload, request.Publication.Input.Payload) {
		t.Fatalf("unexpected helper result or transport state: %+v", result)
	}
}

func TestModerationCommandWithoutEnrolledFactoryFailsClosed(t *testing.T) {
	start := func() error { t.Fatal("helper entered normal startup"); return nil }
	if err := runCommand([]string{moderationSenderArg}, bytes.NewReader(nil), io.Discard, nil, start); err == nil {
		t.Fatal("helper accepted without an authenticated transport factory")
	}
	marker := errors.New("normal startup")
	if err := runCommand(nil, bytes.NewReader(nil), io.Discard, nil, func() error { return marker }); !errors.Is(err, marker) {
		t.Fatalf("normal startup returned %v", err)
	}
}

func TestModerationGrantCheckRequiresWritablePrimary(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := verifyModerationGrants(context.Background(), db, nil); err == nil {
		t.Fatal("missing grant verifier accepted")
	}
	marker := errors.New("owning grants refused")
	called := false
	verify := func(_ context.Context, primary *sql.DB) error {
		called = true
		if primary != db {
			t.Fatal("grant verifier received another pool")
		}
		return marker
	}
	for _, writable := range []bool{false, true} {
		mock.ExpectQuery("SELECT NOT pg_is_in_recovery").WillReturnRows(sqlmock.NewRows([]string{"writable"}).AddRow(writable))
		err := verifyModerationGrants(context.Background(), db, verify)
		if called != writable || err == nil || errors.Is(err, marker) != writable {
			t.Fatalf("writable=%t: verifier called=%t err=%v", writable, called, err)
		}
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := verifyModerationGrants(ctx, db, verify); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled verification returned %v", err)
	}
}

// Wire receives no moderation mode or version, so both modes necessarily use
// the same unconditional Problem provider and shared Goose version verifier.
var _ func(*config.Config) (*problemServer, error) = InitializeApp

func TestProblemStartupSchemaRequiresExactCanonicalVersion(t *testing.T) {
	for _, tc := range []struct {
		name, database  string
		version         int
		applied, wantOK bool
	}{
		{"canonical version", "problem_db", schema.ProblemVersion, true, true},
		{"stale version", "problem_db", schema.ProblemVersion - 1, true, false},
		{"unexpected newer version", "problem_db", schema.ProblemVersion + 1, true, false},
		{"unapplied version", "problem_db", schema.ProblemVersion, false, false},
		{"foreign database", "other_db", schema.ProblemVersion, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			mock.ExpectQuery("SELECT current_database").WillReturnRows(sqlmock.NewRows([]string{"database", "version_id", "is_applied"}).AddRow(tc.database, tc.version, tc.applied))
			if err := schema.VerifyVersion(context.Background(), db, "problem_db", schema.ProblemVersion); (err == nil) != tc.wantOK {
				t.Fatalf("schema verification = %v, want valid = %t", err, tc.wantOK)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestModerationKafkaProfileRequiresVerifiedMutualTLS(t *testing.T) {
	profile := config.KafkaConfig{Brokers: "broker.example:9092"}
	for _, tc := range []struct {
		name   string
		mutate func(*sarama.Config)
		wantOK bool
	}{
		{"verified mTLS", func(*sarama.Config) {}, true},
		{"plaintext", func(c *sarama.Config) { c.Net.TLS.Enable = false }, false},
		{"unverified peer", func(c *sarama.Config) { c.Net.TLS.Config.InsecureSkipVerify = true }, false},
		{"no workload identity", func(c *sarama.Config) { c.Net.TLS.Config.Certificates = nil }, false},
		{"no verified hostname", func(c *sarama.Config) { c.Net.TLS.Config.ServerName = "" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			brokers, _, err := configureModerationBroker(profile, func(c *sarama.Config, _ config.KafkaConfig) error {
				c.Net.TLS.Enable = true
				c.Net.TLS.Config = &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: x509.NewCertPool(), ServerName: "broker.example", Certificates: []tls.Certificate{{}}}
				tc.mutate(c)
				return nil
			})
			if (err == nil) != tc.wantOK || tc.wantOK && (len(brokers) != 1 || brokers[0] != profile.Brokers) {
				t.Fatalf("broker profile accepted = %t, want %t", err == nil, tc.wantOK)
			}
		})
	}
}

func TestModerationKafkaProfileFrameIsStrict(t *testing.T) {
	raw, err := json.Marshal(config.KafkaConfig{Brokers: "broker.example:9092"})
	if err != nil {
		t.Fatal(err)
	}
	profile, err := decodeModerationBrokerProfile(raw)
	if err != nil || profile.Brokers != "broker.example:9092" {
		t.Fatalf("missing profile: %v", err)
	}
	for _, invalid := range []string{
		`null`, `[]`, `{"unknown":true}`, string(raw) + " {}",
		`{"Brokers":"other.example:9092",` + string(raw[1:]),
		strings.Replace(string(raw), `"Brokers"`, `"brokers"`, 1),
	} {
		if _, err := decodeModerationBrokerProfile(json.RawMessage(invalid)); err == nil {
			t.Fatal("invalid frame accepted")
		}
	}
}

func TestCommunityModerationConfigurationDefaultsOffAndRequiresTLS(t *testing.T) {
	for _, tc := range []struct {
		name, value string
		wantError   bool
	}{
		{"disabled", "false", false},
		{"invalid flag", "ambiguous", true},
		{"enabled without authenticated Kafka", "true", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PROBLEM_COMMUNITY_ENABLED", tc.value)
			binding, err := loadCommunityModeration(&config.Config{})
			if binding != nil || (err != nil) != tc.wantError {
				t.Fatalf("binding=%v err=%v", binding, err)
			}
		})
	}
}
