package kafkafixture

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/IBM/sarama"
)

func TestPinnedKafkaIdempotenceWithTopicWriteOnly(t *testing.T) {
	broker := os.Getenv("ASTRACODE_KAFKA_FIXTURE_BROKERS")
	server := os.Getenv("ASTRACODE_KAFKA_FIXTURE_SERVER_NAME")
	clientDir := os.Getenv("ASTRACODE_KAFKA_FIXTURE_CLIENTS")
	caFile := os.Getenv("ASTRACODE_KAFKA_FIXTURE_CA_FILE")
	if broker == "" || server == "" || clientDir == "" || caFile == "" {
		t.Fatal("run inside the disposable Kafka authentication fixture")
	}
	pem, err := os.ReadFile(caFile)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		t.Fatal("invalid fixture trust roots")
	}
	producer := func(t *testing.T, principal, hostname string) (sarama.SyncProducer, error) {
		t.Helper()
		identity := filepath.Join(clientDir, principal)
		cert, err := tls.LoadX509KeyPair(filepath.Join(identity, "tls.crt"), filepath.Join(identity, "tls.key"))
		if err != nil {
			t.Fatal(err)
		}
		cfg := sarama.NewConfig()
		cfg.Version = sarama.V3_7_0_0
		cfg.Net.TLS.Enable = true
		cfg.Net.TLS.Config = &tls.Config{
			MinVersion: tls.VersionTLS12, RootCAs: roots,
			Certificates: []tls.Certificate{cert}, ServerName: hostname,
		}
		cfg.Net.DialTimeout = 2 * time.Second
		cfg.Net.ReadTimeout = 2 * time.Second
		cfg.Net.WriteTimeout = 2 * time.Second
		cfg.Net.MaxOpenRequests = 1
		cfg.Metadata.AllowAutoTopicCreation = false
		cfg.Metadata.Retry.Max = 0
		cfg.Producer.RequiredAcks = sarama.WaitForAll
		cfg.Producer.Idempotent = true
		cfg.Producer.Return.Successes = true
		cfg.Producer.Retry.Max = 3
		return sarama.NewSyncProducer([]string{broker}, cfg)
	}
	for _, tc := range []struct {
		principal string
		topic     string
	}{
		{"submission", "judge.submission.jobs"},
		{"submission", "judge.submission.jobs.dlt"},
		{"judge", "judge.submission.results"},
		{"judge", "judge.submission.jobs.dlt"},
		{"problem", "astracode.problem.events"},
	} {
		t.Run(fmt.Sprintf("%s/%s", tc.principal, tc.topic), func(t *testing.T) {
			client, err := producer(t, tc.principal, server)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			_, _, err = client.SendMessage(&sarama.ProducerMessage{
				Topic: tc.topic, Key: sarama.StringEncoder("fixture"), Value: sarama.StringEncoder("sarama-fixture"),
			})
			if err != nil {
				t.Fatal(err)
			}
			if tc.principal == "submission" && tc.topic == "judge.submission.jobs" {
				_, _, err = client.SendMessage(&sarama.ProducerMessage{
					Topic: "astracode.problem.events", Value: sarama.StringEncoder("denied-fixture"),
				})
				if !errors.Is(err, sarama.ErrTopicAuthorizationFailed) {
					t.Fatalf("unexpected cross-topic publication result: %v", err)
				}
			}
		})
	}
	t.Run("wrong hostname", func(t *testing.T) {
		client, err := producer(t, "problem", "wrong.fixture.invalid")
		if err == nil {
			client.Close()
			t.Fatal("unexpected authenticated connection with wrong hostname")
		}
	})
}
