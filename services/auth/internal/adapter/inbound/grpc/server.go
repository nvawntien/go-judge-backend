package grpc

import (
	"fmt"
	"net"
	"sync"

	"go-judge-system/pkg/config"
	sharedgrpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/metrics"
	authv1 "go-judge-system/pkg/pb/auth/v1"

	"go.uber.org/zap"
	googlegrpc "google.golang.org/grpc"
)

type Server struct {
	public    *PublicUserServer
	ready     chan struct{}
	readyOnce sync.Once
	server    *googlegrpc.Server
	address   string
}

func NewServer(cfg config.ServerConfig, publicUserServer *PublicUserServer, log *zap.Logger) *Server {
	return NewServerWithMetrics(cfg, publicUserServer, log, nil)
}

func NewServerWithMetrics(cfg config.ServerConfig, publicUserServer *PublicUserServer, log *zap.Logger, registry *metrics.Registry) *Server {
	grpcServer := sharedgrpc.NewServer(
		sharedgrpc.WithUnaryServerInterceptor(sharedgrpc.UnaryServerObservability(log, "auth-service", registry)),
		sharedgrpc.WithStreamServerInterceptor(sharedgrpc.StreamServerObservability(log, "auth-service", registry)),
	)
	authv1.RegisterPublicUserServiceServer(grpcServer, publicUserServer)
	return &Server{public: publicUserServer, ready: make(chan struct{}), server: grpcServer, address: cfg.ListenAddress(cfg.GRPCPort)}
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
	s.server.GracefulStop()
}

func (s *Server) Ready() <-chan struct{} { return s.ready }

func (s *Server) ServeStatementLookup(addr, dir, caller string) (func(), error) {
	return sharedgrpc.ServeWorkload(addr, dir, map[string]string{authv1.PublicUserService_ResolvePublicUser_FullMethodName: caller}, func(reg googlegrpc.ServiceRegistrar) { authv1.RegisterPublicUserServiceServer(reg, s.public) })
}
