package grpc

import (
	"bytes"
	"context"
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	sharedgrpc "go-judge-system/pkg/grpc"
	"go-judge-system/pkg/metrics"
	contestv1 "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/contest/internal/application"
	"go.uber.org/zap"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

const (
	privateMaxMessageBytes   = 64 << 10
	privateMaxConcurrentRPCs = 2
	privateRPCTimeout        = 2 * time.Second
	privateShutdownTimeout   = 2 * time.Second
	privateHandshakeTimeout  = time.Second
)

// PrivateServer owns a separate Reminder-only mTLS listener.
type PrivateServer struct {
	server       *googlegrpc.Server
	listener     net.Listener
	notification string
	ready        chan struct{}
	mu           sync.Mutex
	started      bool
	stopped      bool
	stopOnce     sync.Once
	active       sync.WaitGroup
	activeCount  int
}

// NewPrivateServer reserves the private address. Call Stop even before Start.
func NewPrivateServer(address string, transport *tls.Config, notificationURI string, authority *application.ReminderAuthority, log *zap.Logger, registry *metrics.Registry) (*PrivateServer, error) {
	uri, err := url.Parse(notificationURI)
	if authority == nil || strings.TrimSpace(address) == "" || err != nil || uri.Scheme != "spiffe" ||
		uri.Host == "" || uri.Hostname() != uri.Host || uri.Path == "" || uri.User != nil || uri.ForceQuery ||
		uri.RawQuery != "" || uri.Fragment != "" || len(notificationURI) > 256 || uri.String() != notificationURI {
		return nil, errors.New("private Contest listener requires an address, authority and Notification identity")
	}
	secure, err := privateTLSConfig(transport)
	if err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, errors.New("private Contest listener could not bind")
	}
	if log == nil {
		log = zap.NewNop()
	}
	s := &PrivateServer{listener: listener, notification: notificationURI, ready: make(chan struct{})}
	s.server = sharedgrpc.NewServer(
		sharedgrpc.WithServerTransportCredentials(credentials.NewTLS(secure)),
		sharedgrpc.WithServerOption(googlegrpc.MaxRecvMsgSize(privateMaxMessageBytes)),
		sharedgrpc.WithServerOption(googlegrpc.MaxSendMsgSize(privateMaxMessageBytes)),
		sharedgrpc.WithServerOption(googlegrpc.ConnectionTimeout(privateHandshakeTimeout)),
		sharedgrpc.WithUnaryServerInterceptor(sharedgrpc.UnaryServerObservability(log, "contest-service", registry), s.admit),
	)
	contestv1.RegisterReminderAuthorizationServiceServer(s.server, &reminderService{authority: authority})
	return s, nil
}

func privateTLSConfig(transport *tls.Config) (*tls.Config, error) {
	if transport == nil || transport.MinVersion < tls.VersionTLS12 || transport.MinVersion > tls.VersionTLS13 ||
		(transport.MaxVersion != 0 && (transport.MaxVersion < transport.MinVersion || transport.MaxVersion > tls.VersionTLS13)) ||
		transport.ClientAuth != tls.RequireAndVerifyClientCert || transport.ClientCAs == nil || len(transport.ClientCAs.Subjects()) == 0 ||
		transport.GetConfigForClient != nil || transport.GetCertificate != nil || transport.InsecureSkipVerify || len(transport.Certificates) == 0 {
		return nil, errors.New("private Contest listener requires static verified mutual TLS 1.2 or newer")
	}
	secure := transport.Clone()
	secure.ClientCAs = transport.ClientCAs.Clone()
	secure.NextProtos = append([]string(nil), transport.NextProtos...)
	secure.Certificates = append([]tls.Certificate(nil), transport.Certificates...)
	secure.NameToCertificate = nil
	now := time.Now()
	for i := range secure.Certificates {
		cert := &secure.Certificates[i]
		if len(cert.Certificate) == 0 || cert.PrivateKey == nil {
			return nil, errors.New("private Contest listener requires a server certificate and key")
		}
		leaf, err := x509.ParseCertificate(cert.Certificate[0])
		key, ok := cert.PrivateKey.(crypto.Signer)
		if err != nil || !ok || now.Before(leaf.NotBefore) || now.After(leaf.NotAfter) {
			return nil, errors.New("private Contest listener has invalid server credentials")
		}
		serverUsage := len(leaf.ExtKeyUsage) == 0 && len(leaf.UnknownExtKeyUsage) == 0
		for _, usage := range leaf.ExtKeyUsage {
			serverUsage = serverUsage || usage == x509.ExtKeyUsageServerAuth || usage == x509.ExtKeyUsageAny
		}
		certKey, err := x509.MarshalPKIXPublicKey(leaf.PublicKey)
		privateKey, keyErr := x509.MarshalPKIXPublicKey(key.Public())
		if !serverUsage || err != nil || keyErr != nil || !bytes.Equal(certKey, privateKey) {
			return nil, errors.New("private Contest listener has invalid server credentials")
		}
		cert.Leaf = leaf
		cert.Certificate = make([][]byte, len(transport.Certificates[i].Certificate))
		for j, der := range transport.Certificates[i].Certificate {
			cert.Certificate[j] = bytes.Clone(der)
		}
	}
	return secure, nil
}

func (s *PrivateServer) authorize(ctx context.Context, method string) error {
	p, ok := peer.FromContext(ctx)
	if !ok || p == nil {
		return status.Error(codes.Unauthenticated, "verified private identity required")
	}
	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || !info.State.HandshakeComplete || info.State.Version < tls.VersionTLS12 ||
		len(info.State.VerifiedChains) == 0 || len(info.State.VerifiedChains[0]) == 0 || info.State.VerifiedChains[0][0] == nil {
		return status.Error(codes.Unauthenticated, "verified private identity required")
	}
	switch method {
	case contestv1.ReminderAuthorizationService_AuthorizeReminderAttempt_FullMethodName,
		contestv1.ReminderAuthorizationService_ResolveReminderAttempt_FullMethodName,
		contestv1.ReminderAuthorizationService_RecordReminderAttemptOutcome_FullMethodName:
		for _, uri := range info.State.VerifiedChains[0][0].URIs {
			if uri != nil && uri.String() == s.notification {
				return nil
			}
		}
	}
	return status.Error(codes.PermissionDenied, "private method denied")
}

func (s *PrivateServer) admit(ctx context.Context, req any, info *googlegrpc.UnaryServerInfo, next googlegrpc.UnaryHandler) (any, error) {
	if err := s.authorize(ctx, info.FullMethod); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, privateRPCTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, authorityStatus(err)
	}

	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return nil, status.Error(codes.Unavailable, "private listener stopping")
	}
	if s.activeCount >= privateMaxConcurrentRPCs {
		s.mu.Unlock()
		return nil, status.Error(codes.ResourceExhausted, "private RPC capacity exhausted")
	}
	s.activeCount++
	s.active.Add(1)
	s.mu.Unlock()
	defer func() { s.mu.Lock(); s.activeCount--; s.active.Done(); s.mu.Unlock() }()

	response, err := next(ctx, req)
	if ctx.Err() != nil {
		return nil, authorityStatus(ctx.Err())
	}
	return response, err
}

// Start serves synchronously. Ready indicates listener handoff to gRPC.
func (s *PrivateServer) Start() error {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return googlegrpc.ErrServerStopped
	}
	if s.started {
		s.mu.Unlock()
		return errors.New("private Contest listener already started")
	}
	s.started = true
	close(s.ready)
	s.mu.Unlock()
	if err := s.server.Serve(s.listener); err != nil {
		s.mu.Lock()
		stopped := s.stopped
		s.mu.Unlock()
		if !stopped && !errors.Is(err, googlegrpc.ErrServerStopped) {
			return errors.New("private Contest listener could not serve")
		}
	}
	return nil
}

// Stop closes acceptance and waits at most two seconds for admitted calls before
// stopping transports, following the Auth private listener's drain pattern.
func (s *PrivateServer) Stop() {
	s.stopOnce.Do(func() {
		s.mu.Lock()
		s.stopped = true
		s.mu.Unlock()
		_ = s.listener.Close()
		drained := make(chan struct{})
		go func() { s.active.Wait(); close(drained) }()
		timer := time.NewTimer(privateShutdownTimeout)
		defer timer.Stop()
		select {
		case <-drained:
		case <-timer.C:
		}
		s.server.Stop()
	})
}

func (s *PrivateServer) Ready() <-chan struct{} { return s.ready }

func (s *PrivateServer) Addr() net.Addr { return s.listener.Addr() }
