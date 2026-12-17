package kafka

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"go-judge-system/pkg/config"

	"github.com/IBM/sarama"
	"go.uber.org/zap"
)

func NewSyncProducer(cfg config.KafkaConfig, logger *zap.Logger) (sarama.SyncProducer, error) {
	brokers := parseBrokers(cfg.Brokers)
	if len(brokers) == 0 {
		return nil, errors.New("kafka brokers are required")
	}

	saramaCfg := newBaseSaramaConfig()
	if err := ConfigureTransport(saramaCfg, cfg); err != nil {
		return nil, err
	}
	saramaCfg.Producer.RequiredAcks = sarama.WaitForAll
	saramaCfg.Producer.Retry.Max = 3
	saramaCfg.Producer.Retry.Backoff = 250 * time.Millisecond
	saramaCfg.Producer.Return.Successes = true
	saramaCfg.Producer.Idempotent = true
	saramaCfg.Net.MaxOpenRequests = 1

	producer, err := sarama.NewSyncProducer(brokers, saramaCfg)
	if err != nil {
		return nil, err
	}

	logger.Info("kafka sync producer initialized", zap.Strings("brokers", brokers))
	return producer, nil
}

func NewConsumerGroup(cfg config.KafkaConfig, logger *zap.Logger) (sarama.ConsumerGroup, error) {
	brokers := parseBrokers(cfg.Brokers)
	if len(brokers) == 0 {
		return nil, errors.New("kafka brokers are required")
	}

	group := strings.TrimSpace(cfg.ConsumerGroup)
	if group == "" {
		return nil, errors.New("kafka consumer group is required")
	}

	saramaCfg := newBaseSaramaConfig()
	if err := ConfigureTransport(saramaCfg, cfg); err != nil {
		return nil, err
	}
	saramaCfg.Consumer.Group.Rebalance.Strategy = sarama.NewBalanceStrategyRoundRobin()
	saramaCfg.Consumer.Offsets.Initial = sarama.OffsetOldest
	saramaCfg.Consumer.Return.Errors = true

	consumerGroup, err := sarama.NewConsumerGroup(brokers, group, saramaCfg)
	if err != nil {
		return nil, fmt.Errorf("create kafka consumer group: %w", err)
	}

	logger.Info(
		"kafka consumer group initialized",
		zap.Strings("brokers", brokers),
		zap.String("group", group),
	)

	return consumerGroup, nil
}

// ConfigureTransport applies Kafka mTLS without changing Sarama's protocol or retry settings.
func ConfigureTransport(options *sarama.Config, cfg config.KafkaConfig) error {
	if options == nil {
		return errors.New("kafka transport requires a Sarama config")
	}
	transport := cfg.TLS
	if !transport.Enabled {
		if transport.CAFile != "" || transport.CertFile != "" || transport.KeyFile != "" || transport.ServerName != "" {
			return errors.New("kafka TLS inputs require TLS to be enabled")
		}
		return nil
	}
	serverName := strings.TrimSpace(transport.ServerName)
	if transport.CAFile == "" || transport.CertFile == "" || transport.KeyFile == "" || serverName == "" {
		return errors.New("kafka TLS requires a CA file, client certificate, client key and server name")
	}
	caPEM, err := os.ReadFile(transport.CAFile)
	if err != nil {
		return errors.New("kafka TLS CA file is unreadable")
	}
	remaining := bytes.TrimSpace(caPEM)
	if len(remaining) == 0 {
		return errors.New("kafka TLS CA file contains no CA certificates")
	}
	roots := x509.NewCertPool()
	for len(remaining) > 0 {
		block, rest := pem.Decode(remaining)
		if block == nil || block.Type != "CERTIFICATE" {
			return errors.New("kafka TLS CA file contains invalid certificate PEM")
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil || !cert.IsCA {
			return errors.New("kafka TLS CA file contains an invalid CA certificate")
		}
		roots.AddCert(cert)
		remaining = bytes.TrimSpace(rest)
	}
	identity, err := tls.LoadX509KeyPair(transport.CertFile, transport.KeyFile)
	if err != nil {
		return errors.New("kafka TLS client key pair is unreadable or invalid")
	}
	options.Net.TLS.Config = &tls.Config{
		MinVersion:         tls.VersionTLS12,
		RootCAs:            roots,
		Certificates:       []tls.Certificate{identity},
		ServerName:         serverName,
		InsecureSkipVerify: false,
	}
	options.Net.TLS.Enable = true
	return nil
}

func newBaseSaramaConfig() *sarama.Config {
	saramaCfg := sarama.NewConfig()
	saramaCfg.Version = sarama.V3_7_0_0
	saramaCfg.Net.DialTimeout = 10 * time.Second
	saramaCfg.Net.ReadTimeout = 10 * time.Second
	saramaCfg.Net.WriteTimeout = 10 * time.Second
	return saramaCfg
}

func parseBrokers(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}

	parts := strings.Split(raw, ",")
	brokers := make([]string, 0, len(parts))
	for _, part := range parts {
		broker := strings.TrimSpace(part)
		if broker != "" {
			brokers = append(brokers, broker)
		}
	}

	return brokers
}
