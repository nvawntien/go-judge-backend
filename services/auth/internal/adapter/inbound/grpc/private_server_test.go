package grpc

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"math/big"
	"net"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/auth/internal/adapter/inbound/grpc/handler"
	directoryusecase "go-judge-system/services/auth/internal/application/usecase/directory"
	"go-judge-system/services/auth/internal/application/usecase/recipient"
	directory "go-judge-system/services/auth/internal/domain/directory"
	d "go-judge-system/services/auth/internal/domain/emailrecipient"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const privateTestIdentity = "spiffe://astracode.test/notification"

type privateTestReader struct{}

func (privateTestReader) LookupEmailRecipient(context.Context, uuid.UUID) (d.Account, error) {
	return d.Account{}, nil
}

func privateTestTLS(t *testing.T) (*tls.Config, func(string) *tls.Config) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	ca, err = x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	issue := func(identity string, server bool) tls.Certificate {
		t.Helper()
		leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		leaf := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: ca.NotBefore, NotAfter: ca.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
		if server {
			leaf.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
			leaf.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
		} else {
			uri, err := url.Parse(identity)
			if err != nil {
				t.Fatal(err)
			}
			leaf.URIs = []*url.URL{uri}
		}
		der, err := x509.CreateCertificate(rand.Reader, leaf, ca, &leafKey.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: leafKey}
	}
	server := &tls.Config{MinVersion: tls.VersionTLS12, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots, Certificates: []tls.Certificate{issue("", true)}}
	return server, func(identity string) *tls.Config {
		cfg := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "127.0.0.1"}
		if identity != "" {
			cfg.Certificates = []tls.Certificate{issue(identity, false)}
		}
		return cfg
	}
}

func privateTestHandler(t *testing.T) *handler.EmailRecipientHandler {
	t.Helper()
	uc, err := recipient.NewGetEmailRecipient(privateTestReader{})
	if err != nil {
		t.Fatal(err)
	}
	h, err := handler.NewEmailRecipientHandler(uc, privateTestIdentity)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

func TestPrivateServerLoopbackMTLS(t *testing.T) {
	transport, clientTLS := privateTestTLS(t)
	_, otherClientTLS := privateTestTLS(t)
	s, err := NewPrivateServer("127.0.0.1:0", transport, privateTestHandler(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Start() }()
	t.Cleanup(func() {
		s.Stop()
		s.Stop()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("Start did not exit")
		}
	})
	select {
	case <-s.Ready():
	case <-time.After(time.Second):
		t.Fatal("not ready")
	}
	for _, tc := range []struct {
		name, identity string
		code           codes.Code
		untrusted      bool
	}{
		{"authorized", privateTestIdentity, codes.OK, false},
		{"wrong_identity", privateTestIdentity + "-other", codes.PermissionDenied, false},
		{"missing_certificate", "", codes.Unavailable, false},
		{"untrusted_client_certificate", privateTestIdentity, codes.Unavailable, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clientConfig := clientTLS(tc.identity)
			if tc.untrusted {
				clientConfig.Certificates = otherClientTLS(tc.identity).Certificates
			}
			conn, err := googlegrpc.NewClient(s.listener.Addr().String(), googlegrpc.WithTransportCredentials(credentials.NewTLS(clientConfig)))
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			response, err := authv1.NewNotificationRecipientServiceClient(conn).GetEmailRecipient(ctx, &authv1.GetEmailRecipientRequest{UserId: "12345678-1234-4234-8234-123456789abc"})
			if status.Code(err) != tc.code {
				t.Fatalf("code=%v want=%v", status.Code(err), tc.code)
			}
			if tc.code == codes.OK {
				if response.GetIneligible() == nil {
					t.Fatal("missing generated response")
				}
				for _, method := range []string{"/auth.v1.PublicUserService/ResolvePublicUser", "/auth.v1.ModeratorDirectoryService/ListDigestRecipients"} {
					err := conn.Invoke(ctx, method, &authv1.GetEmailRecipientRequest{}, &authv1.GetEmailRecipientResponse{})
					if status.Code(err) != codes.Unimplemented {
						t.Fatalf("unexpected registration: %s code=%v", method, status.Code(err))
					}
				}
			}
		})
	}
}

type privateTestDirectoryStore struct {
	snapshotID uuid.UUID
	members    []uuid.UUID
}

func (s privateTestDirectoryStore) Snapshot(_ context.Context, binding directory.Binding, _ bool) (directory.Snapshot, error) {
	return directory.Snapshot{
		ID: s.snapshotID, Binding: binding, Members: s.members,
		ObservedAt: binding.DueAt.Add(time.Minute), ExpiresAt: binding.DueAt.Add(15 * time.Minute),
	}, nil
}

func TestPrivateServerDirectoryLoopbackMTLS(t *testing.T) {
	due := time.Date(2026, time.December, 12, 2, 0, 0, 0, time.UTC)
	store := privateTestDirectoryStore{
		snapshotID: uuid.New(),
		members: []uuid.UUID{
			uuid.MustParse("12345678-1234-4234-8234-123456789abc"),
			uuid.MustParse("22345678-1234-4234-8234-123456789abc"),
		},
	}
	for _, tc := range []struct {
		name  string
		email bool
	}{{"directory only", false}, {"coexists with email", true}} {
		t.Run(tc.name, func(t *testing.T) {
			usecase, err := directoryusecase.NewListDigestRecipients(store, func() time.Time { return due.Add(time.Minute) }, make([]byte, 32), 2, nil)
			if err != nil {
				t.Fatal(err)
			}
			directoryHandler, err := handler.NewModeratorDirectoryHandler(usecase, privateTestIdentity)
			if err != nil {
				t.Fatal(err)
			}
			var email *handler.EmailRecipientHandler
			if tc.email {
				email = privateTestHandler(t)
			}
			transport, clientTLS := privateTestTLS(t)
			_, otherClientTLS := privateTestTLS(t)
			s, err := NewPrivateServer("127.0.0.1:0", transport, email, directoryHandler)
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- s.Start() }()
			t.Cleanup(func() {
				s.Stop()
				select {
				case err := <-done:
					if err != nil {
						t.Error(err)
					}
				case <-time.After(3 * time.Second):
					t.Error("Directory listener did not stop")
				}
			})
			select {
			case <-s.Ready():
			case <-time.After(time.Second):
				t.Fatal("Directory listener did not become ready")
			}
			for _, peer := range []struct {
				name, identity string
				want           codes.Code
				untrusted      bool
			}{
				{"authorized", privateTestIdentity, codes.OK, false},
				{"wrong URI", privateTestIdentity + "-other", codes.PermissionDenied, false},
				{"missing certificate", "", codes.Unavailable, false},
				{"untrusted certificate", privateTestIdentity, codes.Unavailable, true},
			} {
				t.Run(peer.name, func(t *testing.T) {
					config := clientTLS(peer.identity)
					if peer.untrusted {
						config.Certificates = otherClientTLS(peer.identity).Certificates
					}
					conn, err := googlegrpc.NewClient(s.listener.Addr().String(), googlegrpc.WithTransportCredentials(credentials.NewTLS(config)))
					if err != nil {
						t.Fatal(err)
					}
					defer conn.Close()
					ctx, cancel := context.WithTimeout(context.Background(), time.Second)
					defer cancel()
					client := authv1.NewModeratorDirectoryServiceClient(conn)
					request := &authv1.ListDigestRecipientsRequest{RequestId: uuid.NewString(), DueAt: timestamppb.New(due), PageSize: 1}
					first, err := client.ListDigestRecipients(ctx, request)
					if status.Code(err) != peer.want {
						t.Fatalf("Directory call status %v, want %v", status.Code(err), peer.want)
					}
					if peer.want != codes.OK {
						return
					}
					if len(first.GetUserIds()) != 1 || first.GetUserIds()[0] != store.members[0].String() || first.GetNextPageToken() == "" {
						t.Fatal("first page missing recipient or continuation")
					}
					request.SnapshotId, request.PageToken = &first.SnapshotId, first.NextPageToken
					last, err := client.ListDigestRecipients(ctx, request)
					if err != nil || last.GetSnapshotId() != first.GetSnapshotId() || last.GetNextPageToken() != "" ||
						len(last.GetUserIds()) != 1 || last.GetUserIds()[0] != store.members[1].String() {
						t.Fatalf("Directory complete page failed: %v", err)
					}
					wantEmail := codes.Unimplemented
					if tc.email {
						wantEmail = codes.OK
					}
					_, err = authv1.NewNotificationRecipientServiceClient(conn).GetEmailRecipient(ctx, &authv1.GetEmailRecipientRequest{UserId: store.members[0].String()})
					if status.Code(err) != wantEmail {
						t.Fatalf("Email call status %v, want %v", status.Code(err), wantEmail)
					}
				})
			}
		})
	}
}

func TestPrivateServerConstructorAndPreStartStop(t *testing.T) {
	transport, _ := privateTestTLS(t)
	h := privateTestHandler(t)
	for _, tc := range []struct {
		name   string
		mutate func(*tls.Config)
	}{
		{"old_tls", func(c *tls.Config) { c.MinVersion = tls.VersionTLS11 }},
		{"unverified_client", func(c *tls.Config) { c.ClientAuth = tls.RequireAnyClientCert }},
		{"missing_roots", func(c *tls.Config) { c.ClientCAs = nil }},
		{"missing_certificate", func(c *tls.Config) { c.Certificates = nil }},
		{"missing_key", func(c *tls.Config) { c.Certificates[0].PrivateKey = nil }},
		{"dynamic_config", func(c *tls.Config) {
			c.GetConfigForClient = func(*tls.ClientHelloInfo) (*tls.Config, error) { return transport, nil }
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := transport.Clone()
			cfg.Certificates = append([]tls.Certificate(nil), transport.Certificates...)
			tc.mutate(cfg)
			s, err := NewPrivateServer("127.0.0.1:0", cfg, h, nil)
			if err == nil {
				s.Stop()
				t.Fatal("invalid config accepted")
			}
		})
	}
	if s, err := NewPrivateServer("127.0.0.1:0", transport, nil, nil); err == nil {
		s.Stop()
		t.Fatal("nil email accepted")
	}
	s, err := NewPrivateServer("127.0.0.1:0", transport, h, nil)
	if err != nil {
		t.Fatal(err)
	}
	address := s.listener.Addr().String()
	if other, err := NewPrivateServer(address, transport, h, nil); err == nil {
		other.Stop()
		t.Fatal("address collision accepted")
	}
	s.Stop()
	s.Stop()
	select {
	case <-s.Ready():
		t.Fatal("unstarted server ready")
	default:
	}
	if err := s.Start(); err == nil {
		t.Fatal("stopped server started")
	}
	listener, err := net.Listen("tcp", address)
	if err != nil {
		t.Fatal("unstarted listener not released")
	}
	listener.Close()
	if transport.NextProtos != nil || transport.ClientAuth != tls.RequireAndVerifyClientCert {
		t.Fatal("caller TLS configuration mutated")
	}
}

func TestPrivateAdmissionBoundsConcurrencyAndDeadline(t *testing.T) {
	server := &PrivateServer{}
	interceptor := server.admit
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := interceptor(context.Background(), nil, nil, func(context.Context, any) (any, error) { entered <- struct{}{}; <-release; return nil, nil })
			results <- err
		}()
	}
	for range 2 {
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("admitted calls did not enter")
		}
	}
	_, err := interceptor(context.Background(), nil, nil, func(context.Context, any) (any, error) { t.Error("over-capacity handler invoked"); return nil, nil })
	if status.Code(err) != codes.ResourceExhausted {
		t.Fatalf("capacity result: %v", err)
	}
	close(release)
	for range 2 {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err = interceptor(ctx, nil, nil, func(ctx context.Context, _ any) (any, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > time.Second {
			t.Error("earlier caller deadline lost")
		}
		<-ctx.Done()
		return nil, nil
	})
	if status.Code(err) != codes.DeadlineExceeded {
		t.Fatalf("deadline result: %v", err)
	}
	_, err = interceptor(context.Background(), nil, nil, func(ctx context.Context, _ any) (any, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 2*time.Second {
			t.Error("server deadline missing")
		}
		return nil, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

type privateAcceptSignal struct {
	net.Listener
	accepted chan struct{}
}

func (l privateAcceptSignal) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err == nil {
		return &privateReadSignal{Conn: c, reading: l.accepted}, nil
	}
	return c, err
}

type privateReadSignal struct {
	net.Conn
	reading chan struct{}
	once    sync.Once
}

func (c *privateReadSignal) Read(b []byte) (int, error) {
	c.once.Do(func() { close(c.reading) })
	return c.Conn.Read(b)
}

func TestPrivateShutdownBoundsPendingTLS(t *testing.T) {
	transport, _ := privateTestTLS(t)
	s, err := NewPrivateServer("127.0.0.1:0", transport, privateTestHandler(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	accepted := make(chan struct{})
	s.listener = privateAcceptSignal{s.listener, accepted}
	served := make(chan error, 1)
	go func() { served <- s.Start() }()
	raw, err := net.Dial("tcp", s.listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer raw.Close()
	<-accepted
	// Send an incomplete TLS record to exercise an accepted handshake.
	_, _ = raw.Write([]byte{0x16})
	stopped := make(chan struct{})
	go func() { s.Stop(); close(stopped) }()
	select {
	case <-stopped:
	case <-time.After(3 * time.Second):
		raw.Close()
		<-stopped
		t.Error("pending TLS defeated shutdown bound")
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
}

type privateBlockedReader struct {
	entered, canceled chan struct{}
	release           <-chan struct{}
}

func (r privateBlockedReader) LookupEmailRecipient(ctx context.Context, _ uuid.UUID) (d.Account, error) {
	close(r.entered)
	<-ctx.Done()
	close(r.canceled)
	<-r.release
	return d.Account{}, nil
}

func TestPrivateShutdownBoundsDisconnectedHandler(t *testing.T) {
	transport, clientTLS := privateTestTLS(t)
	entered, canceled, release := make(chan struct{}), make(chan struct{}), make(chan struct{})
	uc, err := recipient.NewGetEmailRecipient(privateBlockedReader{entered, canceled, release})
	if err != nil {
		t.Fatal(err)
	}
	handler, err := handler.NewEmailRecipientHandler(uc, privateTestIdentity)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewPrivateServer("127.0.0.1:0", transport, handler, nil)
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- s.Start() }()
	conn, err := googlegrpc.NewClient(s.listener.Addr().String(), googlegrpc.WithTransportCredentials(credentials.NewTLS(clientTLS(privateTestIdentity))))
	if err != nil {
		t.Fatal(err)
	}
	rpc := make(chan error, 1)
	go func() {
		_, err := authv1.NewNotificationRecipientServiceClient(conn).GetEmailRecipient(context.Background(), &authv1.GetEmailRecipientRequest{UserId: "12345678-1234-4234-8234-123456789abc"})
		rpc <- err
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		conn.Close()
		close(release)
		s.Stop()
		t.Fatal("RPC did not enter")
	}
	conn.Close()
	<-canceled
	stopped := make(chan struct{})
	go func() { s.Stop(); close(stopped) }()
	select {
	case <-stopped:
		close(release)
	case <-time.After(3 * time.Second):
		close(release)
		<-stopped
		t.Error("disconnected handler defeated shutdown bound")
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
	<-rpc
}
