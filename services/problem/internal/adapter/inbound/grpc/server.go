package grpc

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"go-judge-system/pkg/config"
	sharedgrpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/metrics"
	problemv1 "go-judge-system/pkg/pb/problem/v1"

	"go.uber.org/zap"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
)

type Server struct {
	ready     chan struct{}
	readyOnce sync.Once
	server    *googlegrpc.Server
	address   string
}

func NewServer(cfg config.ServerConfig, problemServer *ProblemServer, log *zap.Logger) *Server {
	return NewServerWithMetrics(cfg, problemServer, log, nil)
}

func NewServerWithMetrics(cfg config.ServerConfig, problemServer *ProblemServer, log *zap.Logger, registry *metrics.Registry) *Server {
	grpcServer := sharedgrpc.NewServer(
		sharedgrpc.WithUnaryServerInterceptor(sharedgrpc.UnaryServerObservability(log, "problem-service", registry)),
		sharedgrpc.WithStreamServerInterceptor(sharedgrpc.StreamServerObservability(log, "problem-service", registry)),
	)
	problemv1.RegisterProblemServiceServer(grpcServer, problemServer)

	return &Server{ready: make(chan struct{}),
		server:  grpcServer,
		address: cfg.ListenAddress(cfg.GRPCPort),
	}
}

// NewPrivateReviewDigestServer registers only the read-only Digest method on
// the dedicated verified workload listener.
func NewPrivateReviewDigestServer(address string, handler *ReviewDigestServer, trust *tls.Config, log *zap.Logger, registry *metrics.Registry) (*Server, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" || handler == nil || trust == nil ||
		trust.ClientAuth != tls.RequireAndVerifyClientCert || trust.ClientCAs == nil ||
		trust.MinVersion < tls.VersionTLS12 || (len(trust.Certificates) == 0 && trust.GetCertificate == nil) {
		return nil, errors.New("invalid private Problem Digest listener configuration")
	}
	server := sharedgrpc.NewServer(
		sharedgrpc.WithServerTransportCredentials(credentials.NewTLS(trust.Clone())),
		sharedgrpc.WithUnaryServerInterceptor(sharedgrpc.UnaryServerObservability(log, "problem-service", registry)),
	)
	problemv1.RegisterReviewDigestServiceServer(server, handler)
	return &Server{ready: make(chan struct{}), server: server, address: address}, nil
}

func (s *Server) Start() error {
	listener, err := net.Listen("tcp", s.address)
	if err != nil {
		return fmt.Errorf("listen for gRPC on %s: %w", s.address, err)
	}

	s.readyOnce.Do(func() {
		if s.ready != nil {
			close(s.ready)
		}
	})
	if err := s.server.Serve(listener); err != nil && !errors.Is(err, googlegrpc.ErrServerStopped) {
		return fmt.Errorf("serve gRPC on %s: %w", s.address, err)
	}

	return nil
}

func (s *Server) Ready() <-chan struct{} { return s.ready }

func (s *Server) Stop() { s.server.GracefulStop() }

// Shutdown reserves part of the shutdown window to close transports if
// handlers cannot drain. A handler that ignores cancellation cannot hold the
// application past the deadline.
func (s *Server) Shutdown(ctx context.Context) error {
	deadline, ok := ctx.Deadline()
	if !ok {
		return errors.New("gRPC shutdown requires a deadline")
	}
	reserve := min(time.Second, max(0, time.Until(deadline)/10))
	grace, cancel := context.WithDeadline(ctx, deadline.Add(-reserve))
	defer cancel()

	drained := make(chan struct{})
	go func() {
		defer close(drained)
		s.server.GracefulStop()
	}()
	select {
	case <-drained:
		return nil
	case <-grace.Done():
	}

	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		s.server.Stop()
	}()
	select {
	case <-stopped:
	case <-ctx.Done():
	}
	return grace.Err()
}
