package grpc

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	sharedgrpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/metrics"
	submissionv1 "go-judge-system/pkg/pb/submission/v1"
	"go-judge-system/services/submission/internal/adapter/inbound/grpc/handler"
	"go-judge-system/services/submission/internal/application/usecase/revieweligibility"

	"go.uber.org/zap"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/stats"
	"google.golang.org/grpc/status"
)

const (
	reviewSolveMaxMessageBytes   = 64 << 10
	reviewSolveMaxConcurrentRPCs = 2
	reviewSolveHandshakeTimeout  = time.Second
	reviewSolveShutdownTimeout   = 2 * time.Second
)

// ReviewSolveServer serves only the private ReviewSolveService.
type ReviewSolveServer struct {
	server *googlegrpc.Server

	mu       sync.Mutex
	listener net.Listener
	stopping bool
	active   int
	drained  chan struct{}
	stopped  chan struct{}
	stopOnce sync.Once
	stopErr  error
}

func NewReviewSolveServer(transport *tls.Config, service *revieweligibility.Service, problemIdentity string, log *zap.Logger, registry *metrics.Registry) (*ReviewSolveServer, error) {
	review, err := handler.NewReviewSolveHandler(service, problemIdentity)
	if err != nil {
		return nil, err
	}
	if transport == nil || transport.MinVersion < tls.VersionTLS12 || transport.MinVersion > tls.VersionTLS13 ||
		(transport.MaxVersion != 0 && (transport.MaxVersion < transport.MinVersion || transport.MaxVersion > tls.VersionTLS13)) ||
		transport.ClientAuth != tls.RequireAndVerifyClientCert || transport.InsecureSkipVerify ||
		transport.ClientCAs == nil || len(transport.ClientCAs.Subjects()) == 0 || len(transport.Certificates) == 0 ||
		transport.GetConfigForClient != nil || transport.GetCertificate != nil {
		return nil, errors.New("private Submission listener requires static verified mutual TLS 1.2 or newer")
	}
	for _, cert := range transport.Certificates {
		if len(cert.Certificate) == 0 || len(cert.Certificate[0]) == 0 || cert.PrivateKey == nil {
			return nil, errors.New("private Submission listener requires a server certificate and key")
		}
	}
	tlsConfig := transport.Clone()
	tlsConfig.ClientCAs = transport.ClientCAs.Clone()
	tlsConfig.Certificates = append([]tls.Certificate(nil), transport.Certificates...)
	for i := range tlsConfig.Certificates {
		chain := transport.Certificates[i].Certificate
		tlsConfig.Certificates[i].Certificate = make([][]byte, len(chain))
		for j, der := range chain {
			tlsConfig.Certificates[i].Certificate[j] = bytes.Clone(der)
		}
	}
	tlsConfig.NameToCertificate = nil
	tlsConfig.NextProtos = []string{"h2"}
	if log == nil {
		log = zap.NewNop()
	}
	s := &ReviewSolveServer{drained: make(chan struct{}), stopped: make(chan struct{})}
	s.server = sharedgrpc.NewServer(
		sharedgrpc.WithServerTransportCredentials(credentials.NewTLS(tlsConfig)),
		sharedgrpc.WithServerOption(googlegrpc.MaxRecvMsgSize(reviewSolveMaxMessageBytes)),
		sharedgrpc.WithServerOption(googlegrpc.MaxSendMsgSize(reviewSolveMaxMessageBytes)),
		sharedgrpc.WithServerOption(googlegrpc.ConnectionTimeout(reviewSolveHandshakeTimeout)),
		sharedgrpc.WithServerOption(googlegrpc.StatsHandler(reviewSolveDrain{server: s})),
		sharedgrpc.WithUnaryServerInterceptor(sharedgrpc.UnaryServerObservability(log, "submission-service", registry), s.admit),
	)
	submissionv1.RegisterReviewSolveServiceServer(s.server, review)
	return s, nil
}

func (s *ReviewSolveServer) admit(ctx context.Context, req any, _ *googlegrpc.UnaryServerInfo, next googlegrpc.UnaryHandler) (any, error) {
	s.mu.Lock()
	if s.stopping {
		s.mu.Unlock()
		return nil, status.Error(codes.Unavailable, "private listener stopping")
	}
	if s.active >= reviewSolveMaxConcurrentRPCs {
		s.mu.Unlock()
		return nil, status.Error(codes.ResourceExhausted, "private RPC capacity exhausted")
	}
	s.active++
	s.mu.Unlock()
	*ctx.Value(reviewSolveCallKey{}).(*bool) = true
	return next(ctx, req)
}

type reviewSolveCallKey struct{}

// Track admission through the RPC's last write so shutdown can drain replies.
type reviewSolveDrain struct {
	server *ReviewSolveServer
}

func (d reviewSolveDrain) TagRPC(ctx context.Context, _ *stats.RPCTagInfo) context.Context {
	return context.WithValue(ctx, reviewSolveCallKey{}, new(bool))
}

func (d reviewSolveDrain) HandleRPC(ctx context.Context, event stats.RPCStats) {
	if _, ended := event.(*stats.End); !ended || !*ctx.Value(reviewSolveCallKey{}).(*bool) {
		return
	}
	s := d.server
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active--
	if s.stopping && s.active == 0 {
		close(s.drained)
	}
}

func (reviewSolveDrain) TagConn(ctx context.Context, _ *stats.ConnTagInfo) context.Context {
	return ctx
}

func (reviewSolveDrain) HandleConn(context.Context, stats.ConnStats) {}

// Serve takes ownership of listener and serves synchronously. A server can serve once.
func (s *ReviewSolveServer) Serve(listener net.Listener) error {
	if listener == nil {
		return errors.New("private Submission listener is required")
	}
	s.mu.Lock()
	if s.listener != nil {
		s.mu.Unlock()
		return errors.New("private Submission listener already served")
	}
	if s.stopping {
		s.mu.Unlock()
		_ = listener.Close()
		return errors.New("private Submission listener is stopped")
	}
	s.listener = listener
	s.mu.Unlock()
	err := s.server.Serve(listener)
	s.mu.Lock()
	stopping := s.stopping
	s.mu.Unlock()
	if err != nil && !stopping {
		return fmt.Errorf("serve private Submission listener: %w", err)
	}
	return nil
}

// Stop closes the listener, drains admitted reads within the caller's context
// and a two-second ceiling, then closes transports. Forced gRPC Stop avoids
// waiting indefinitely on handlers after clients have disconnected.
func (s *ReviewSolveServer) Stop(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, reviewSolveShutdownTimeout)
	defer cancel()
	s.stopOnce.Do(func() {
		s.mu.Lock()
		s.stopping = true
		listener := s.listener
		if s.active == 0 {
			close(s.drained)
		}
		s.mu.Unlock()

		go func() {
			defer close(s.stopped)
			if listener != nil {
				_ = listener.Close()
			}
			select {
			case <-s.drained:
			case <-ctx.Done():
				s.stopErr = ctx.Err()
			}
			s.server.Stop()
		}()
	})
	select {
	case <-s.stopped:
		return s.stopErr
	case <-ctx.Done():
		return ctx.Err()
	}
}
