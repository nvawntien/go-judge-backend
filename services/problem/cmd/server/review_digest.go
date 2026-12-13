package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/IBM/sarama"
	"go-judge-system/pkg/config"
	inboundgrpc "go-judge-system/services/problem/internal/adapter/inbound/grpc"
	"go-judge-system/services/problem/internal/adapter/outbound/persistence/postgres"
	digestapp "go-judge-system/services/problem/internal/application/usecase/reviewdigest"
)

type reviewDigestClock struct{}

func (reviewDigestClock) Now() time.Time { return time.Now() }

func (s *problemServer) newDigestListener(ctx context.Context) (*inboundgrpc.Server, error) {
	flag, configured := os.LookupEnv("PROBLEM_DIGEST_ENABLED")
	if !configured {
		return nil, nil
	}
	enabled, err := strconv.ParseBool(flag)
	if err != nil {
		return nil, errors.New("invalid Problem Digest enablement")
	}
	if !enabled {
		return nil, nil
	}

	pair, err := tls.LoadX509KeyPair(os.Getenv("PROBLEM_DIGEST_TLS_CERT_FILE"), os.Getenv("PROBLEM_DIGEST_TLS_KEY_FILE"))
	if err != nil {
		return nil, errors.New("Problem Digest server credentials unavailable")
	}
	pem, err := os.ReadFile(os.Getenv("PROBLEM_DIGEST_CLIENT_CA_FILE"))
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(pem) {
		return nil, errors.New("Problem Digest client trust roots unavailable")
	}
	primary, err := s.primary.DB()
	if err != nil {
		return nil, err
	}
	// Digest can be selected independently of the Kafka producer. It must
	// verify the primary, lifecycle schema and scoped grants before listening.
	if err := verifyModerationGrants(ctx, primary, postgres.VerifyReviewDigestRuntimeSchema); err != nil {
		return nil, err
	}
	clock := reviewDigestClock{}
	service := digestapp.New(postgres.NewAuditedReviewDigestRepository(primary, clock), clock)
	handler, err := inboundgrpc.NewReviewDigestServer(service, os.Getenv("PROBLEM_DIGEST_NOTIFICATION_URI"), 8, clock)
	if err != nil {
		return nil, err
	}
	trust := &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots}
	return inboundgrpc.NewPrivateReviewDigestServer(os.Getenv("PROBLEM_DIGEST_LISTEN_ADDRESS"), handler, trust, s.app.Logger, s.registry)
}

func (s *problemServer) runWithDigest(ctx context.Context, moderation *moderationBinding, configure func(*sarama.Config, config.KafkaConfig) error) (err error) {
	listener, err := s.newDigestListener(ctx)
	if err != nil {
		return err
	}
	if listener == nil {
		return s.run(ctx, moderation, configure)
	}
	active, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	go func() {
		done <- listener.Start()
		cancel()
	}()
	// Begin the private listener drain at the same cancellation boundary
	// as the main transports and relay, within the existing shutdown window.
	drained := make(chan error, 1)
	go func() {
		<-active.Done()
		shutdown, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		shutdownErr := listener.Shutdown(shutdown)
		select {
		case serveErr := <-done:
			drained <- errors.Join(shutdownErr, serveErr)
		case <-shutdown.Done():
			drained <- errors.Join(shutdownErr, shutdown.Err())
		}
	}()
	defer func() {
		cancel()
		err = errors.Join(err, <-drained)
	}()
	select {
	case <-listener.Ready():
		if active.Err() != nil {
			return nil
		}
		return s.run(active, moderation, configure)
	case <-active.Done():
		return nil
	}
}
