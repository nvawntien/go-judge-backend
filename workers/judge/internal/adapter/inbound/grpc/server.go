package grpc

import (
	"fmt"
	"net"
	"sync"

	"go-judge-system/pkg/config"
	sharedgrpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/metrics"
	judgev1 "go-judge-system/pkg/pb/judge/v1"

	"go.uber.org/zap"
	googlegrpc "google.golang.org/grpc"
)

type Server struct {
	ready     chan struct{}
	readyOnce sync.Once
	server    *googlegrpc.Server
	address   string
}

func NewServer(cfg config.ServerConfig, judgeServer *JudgeServer, log *zap.Logger) *Server {
	return NewServerWithMetrics(cfg, judgeServer, log, nil)
}

func NewServerWithMetrics(cfg config.ServerConfig, judgeServer *JudgeServer, log *zap.Logger, registry *metrics.Registry) *Server {
	grpcServer := sharedgrpc.NewServer(
		sharedgrpc.WithUnaryServerInterceptor(sharedgrpc.UnaryServerObservability(log, "judge-worker", registry)),
		sharedgrpc.WithStreamServerInterceptor(sharedgrpc.StreamServerObservability(log, "judge-worker", registry)),
	)
	judgev1.RegisterJudgeServiceServer(grpcServer, judgeServer)

	return &Server{ready: make(chan struct{}),
		server:  grpcServer,
		address: fmt.Sprintf(":%d", cfg.GRPCPort),
	}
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
	if err := s.server.Serve(listener); err != nil {
		return fmt.Errorf("serve gRPC on %s: %w", s.address, err)
	}
	return nil
}

func (s *Server) Stop() {
	if s != nil && s.server != nil {
		s.server.GracefulStop()
	}
}

func (s *Server) Ready() <-chan struct{} { return s.ready }
