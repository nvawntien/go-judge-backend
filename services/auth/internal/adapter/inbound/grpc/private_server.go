package grpc

import (
	"bytes"
	"context"
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"

	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/auth/internal/adapter/inbound/grpc/handler"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
)

const (
	privateMaxMessageBytes   = 64 << 10
	privateMaxConcurrentRPCs = 2
	privateRPCTimeout        = 2 * time.Second
	privateShutdownTimeout   = 2 * time.Second
	privateHandshakeTimeout  = time.Second
)

// PrivateServer owns only the Auth notification RPCs and a separate mTLS listener.
// Construction reserves the address; callers must Stop even if Start is never called.
type PrivateServer struct {
	server      *googlegrpc.Server
	listener    net.Listener
	ready       chan struct{}
	mu          sync.Mutex
	started     bool
	stopped     bool
	stopOnce    sync.Once
	stopDone    chan struct{}
	active      sync.WaitGroup
	activeCount int
}

// NewPrivateServer requires static server credentials, verified client roots and
// TLS 1.2 or newer. It registers the independently enabled Auth services.
func NewPrivateServer(address string, transport *tls.Config, email *handler.EmailRecipientHandler, directory *handler.ModeratorDirectoryHandler) (*PrivateServer, error) {
	if strings.TrimSpace(address) == "" || (email == nil && directory == nil) {
		return nil, errors.New("private Auth listener requires an address and at least one handler")
	}
	if transport == nil || transport.MinVersion < tls.VersionTLS12 || transport.MinVersion > tls.VersionTLS13 ||
		(transport.MaxVersion != 0 && (transport.MaxVersion < transport.MinVersion || transport.MaxVersion > tls.VersionTLS13)) ||
		transport.ClientAuth != tls.RequireAndVerifyClientCert || transport.ClientCAs == nil || len(transport.ClientCAs.Subjects()) == 0 ||
		transport.GetConfigForClient != nil || transport.GetCertificate != nil || transport.InsecureSkipVerify || len(transport.Certificates) == 0 {
		return nil, errors.New("private Auth listener requires static verified mutual TLS 1.2 or newer")
	}
	for _, cert := range transport.Certificates {
		if len(cert.Certificate) == 0 || cert.PrivateKey == nil {
			return nil, errors.New("private Auth listener requires a server certificate and key")
		}
		leaf, err := x509.ParseCertificate(cert.Certificate[0])
		signer, ok := cert.PrivateKey.(crypto.Signer)
		if err != nil || !ok {
			return nil, errors.New("private Auth listener has invalid server credentials")
		}
		now := time.Now()
		if now.Before(leaf.NotBefore) || now.After(leaf.NotAfter) {
			return nil, errors.New("private Auth listener server certificate is outside its validity period")
		}
		serverUsage := len(leaf.ExtKeyUsage) == 0 && len(leaf.UnknownExtKeyUsage) == 0
		for _, usage := range leaf.ExtKeyUsage {
			if usage == x509.ExtKeyUsageServerAuth || usage == x509.ExtKeyUsageAny {
				serverUsage = true
			}
		}
		if !serverUsage {
			return nil, errors.New("private Auth listener certificate does not permit server authentication")
		}
		certKey, err := x509.MarshalPKIXPublicKey(leaf.PublicKey)
		if err != nil {
			return nil, errors.New("private Auth listener has invalid server credentials")
		}
		privateKey, err := x509.MarshalPKIXPublicKey(signer.Public())
		if err != nil || !bytes.Equal(certKey, privateKey) {
			return nil, errors.New("private Auth listener has mismatched server credentials")
		}
	}
	tlsConfig := transport.Clone()
	tlsConfig.ClientCAs = transport.ClientCAs.Clone()
	tlsConfig.NextProtos = append([]string(nil), transport.NextProtos...)
	tlsConfig.Certificates = append([]tls.Certificate(nil), transport.Certificates...)
	for i := range tlsConfig.Certificates {
		tlsConfig.Certificates[i].Certificate = make([][]byte, len(transport.Certificates[i].Certificate))
		for j, der := range transport.Certificates[i].Certificate {
			tlsConfig.Certificates[i].Certificate[j] = bytes.Clone(der)
		}
	}
	// Use only the credentials validated above, never an unvalidated legacy map.
	tlsConfig.NameToCertificate = nil
	listener, err := net.Listen("tcp", address)
	if err != nil {
		return nil, fmt.Errorf("bind private Auth listener: %w", err)
	}
	private := &PrivateServer{listener: listener, ready: make(chan struct{}), stopDone: make(chan struct{})}
	server := googlegrpc.NewServer(
		googlegrpc.Creds(credentials.NewTLS(tlsConfig)),
		googlegrpc.MaxRecvMsgSize(privateMaxMessageBytes),
		googlegrpc.MaxSendMsgSize(privateMaxMessageBytes),
		googlegrpc.ConnectionTimeout(privateHandshakeTimeout),
		googlegrpc.UnaryInterceptor(private.admit),
	)
	if email != nil {
		authv1.RegisterNotificationRecipientServiceServer(server, email)
	}
	if directory != nil {
		authv1.RegisterModeratorDirectoryServiceServer(server, directory)
	}
	private.server = server
	return private, nil
}

// Admit and drain under the same lock: once Stop marks the listener stopped,
// no new Add can race the shutdown Wait. Capacity remains non-queuing.
func (s *PrivateServer) admit(ctx context.Context, req any, _ *googlegrpc.UnaryServerInfo, next googlegrpc.UnaryHandler) (any, error) {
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
	ctx, cancel := context.WithTimeout(ctx, privateRPCTimeout)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, status.FromContextError(err).Err()
	}
	response, err := next(ctx, req)
	if ctx.Err() != nil {
		return nil, status.FromContextError(ctx.Err()).Err()
	}
	return response, err
}

// Start serves synchronously. Ready closes once the reserved listener is handed
// to serving; it does not assert database or managed-environment readiness.
func (s *PrivateServer) Start() error {
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return googlegrpc.ErrServerStopped
	}
	if s.started {
		s.mu.Unlock()
		return errors.New("private Auth listener already started")
	}
	s.started = true
	close(s.ready)
	s.mu.Unlock()
	if err := s.server.Serve(s.listener); err != nil {
		s.mu.Lock()
		stopped := s.stopped
		s.mu.Unlock()
		if stopped || errors.Is(err, googlegrpc.ErrServerStopped) {
			return nil
		}
		return fmt.Errorf("serve private Auth listener: %w", err)
	}
	return nil
}

// Stop drains admitted application calls before closing transports. Do not call
// grpc.GracefulStop: pinned grpc1.82 can hold its mutex waiting for a disconnected
// handler, preventing a concurrent forced Stop. Stop itself does not wait for
// handlers; pending TLS/HTTP2 handshakes have their own one-second bound.
func (s *PrivateServer) Stop() {
	s.stopOnce.Do(func() {
		defer close(s.stopDone)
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
	<-s.stopDone
}

func (s *PrivateServer) Ready() <-chan struct{} { return s.ready }
