package grpc

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

const recipientTestURI = "spiffe://astracode.example.invalid/notification"
const recipientTestServerName = "auth.example.invalid"
const recipientPrivateError = "synthetic-password recipient@example.invalid private-provider-detail"

type recipientCall struct {
	id       string
	deadline time.Time
}
type recipientClientStub struct {
	mu     sync.Mutex
	calls  []recipientCall
	invoke func(context.Context) (*authv1.GetEmailRecipientResponse, error)
}

func (s *recipientClientStub) GetEmailRecipient(ctx context.Context, req *authv1.GetEmailRecipientRequest, _ ...googlegrpc.CallOption) (*authv1.GetEmailRecipientResponse, error) {
	deadline, _ := ctx.Deadline()
	s.mu.Lock()
	s.calls = append(s.calls, recipientCall{id: req.GetUserId(), deadline: deadline})
	s.mu.Unlock()
	return s.invoke(ctx)
}
func (s *recipientClientStub) recorded() []recipientCall {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]recipientCall(nil), s.calls...)
}
func recipientEligible(address string) *authv1.GetEmailRecipientResponse {
	return &authv1.GetEmailRecipientResponse{Result: &authv1.GetEmailRecipientResponse_Eligible{Eligible: &authv1.EligibleEmailRecipient{Address: address}}}
}
func recipientIneligible() *authv1.GetEmailRecipientResponse {
	return &authv1.GetEmailRecipientResponse{Result: &authv1.GetEmailRecipientResponse_Ineligible{Ineligible: &authv1.RecipientIneligible{}}}
}
func recipientAssertUnavailable(t *testing.T, got entity.EmailRecipient, err error) {
	t.Helper()
	if got != (entity.EmailRecipient{}) || err != domain.ErrUnavailable {
		t.Fatalf("ResolveCurrent = %+v, %v; want zero recipient and sanitized Unavailable", got, err)
	}
	for _, private := range strings.Fields(recipientPrivateError) {
		if strings.Contains(err.Error(), private) {
			t.Fatal("private RPC data escaped in returned error")
		}
	}
}

func TestAuthEmailRecipientMapping(t *testing.T) {
	unknown := []byte{0x1a, 0x00} // Future oneof field 3, length-delimited empty value.
	unknownResponse := &authv1.GetEmailRecipientResponse{}
	unknownResponse.ProtoReflect().SetUnknown(unknown)
	knownAndUnknown := recipientEligible("recipient@example.invalid")
	knownAndUnknown.ProtoReflect().SetUnknown(unknown)
	eligibleUnknown := recipientEligible("recipient@example.invalid")
	eligibleUnknown.GetEligible().ProtoReflect().SetUnknown(unknown)
	ineligibleUnknown := recipientIneligible()
	ineligibleUnknown.GetIneligible().ProtoReflect().SetUnknown(unknown)
	var typedNilEligible *authv1.GetEmailRecipientResponse_Eligible
	var typedNilIneligible *authv1.GetEmailRecipientResponse_Ineligible
	for _, tc := range []struct {
		name        string
		response    *authv1.GetEmailRecipientResponse
		rpcErr      error
		want        entity.EmailRecipient
		unavailable bool
	}{
		{name: "current", response: recipientEligible("recipient@example.invalid"), want: entity.EmailRecipient{Eligible: true, Address: "recipient@example.invalid"}},
		{name: "ineligible", response: recipientIneligible()},
		{name: "nil_response", unavailable: true},
		{name: "missing_oneof", response: &authv1.GetEmailRecipientResponse{}, unavailable: true},
		{name: "unknown_oneof", response: unknownResponse, unavailable: true},
		{name: "known_plus_unknown", response: knownAndUnknown, unavailable: true},
		{name: "eligible_unknown_fields", response: eligibleUnknown, unavailable: true},
		{name: "ineligible_unknown_fields", response: ineligibleUnknown, unavailable: true},
		{name: "typed_nil_eligible", response: &authv1.GetEmailRecipientResponse{Result: typedNilEligible}, unavailable: true},
		{name: "typed_nil_ineligible", response: &authv1.GetEmailRecipientResponse{Result: typedNilIneligible}, unavailable: true},
		{name: "nil_eligible_payload", response: &authv1.GetEmailRecipientResponse{Result: &authv1.GetEmailRecipientResponse_Eligible{}}, unavailable: true},
		{name: "nil_ineligible_payload", response: &authv1.GetEmailRecipientResponse{Result: &authv1.GetEmailRecipientResponse_Ineligible{}}, unavailable: true},
		{name: "raw_failure", rpcErr: errors.New(recipientPrivateError), unavailable: true},
		{name: "status_failure", rpcErr: status.Error(codes.Unavailable, recipientPrivateError), unavailable: true},
		{name: "response_and_failure", response: recipientEligible("recipient@example.invalid"), rpcErr: status.Error(codes.PermissionDenied, recipientPrivateError), unavailable: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &recipientClientStub{invoke: func(context.Context) (*authv1.GetEmailRecipientResponse, error) { return tc.response, tc.rpcErr }}
			adapter := &AuthEmailRecipient{client: stub}
			// Parse a noncanonical textual form; wire identity must be canonical UUID.
			id := uuid.MustParse("ABCDEF01-2345-4678-9ABC-DEF012345678")
			start := time.Now()
			got, err := adapter.ResolveCurrent(context.Background(), id)
			if tc.unavailable {
				recipientAssertUnavailable(t, got, err)
			} else if err != nil || got != tc.want {
				t.Fatalf("ResolveCurrent = %+v, %v; want %+v", got, err, tc.want)
			}
			calls := stub.recorded()
			if len(calls) != 1 || calls[0].id != "abcdef01-2345-4678-9abc-def012345678" {
				t.Fatalf("RPC calls = %+v", calls)
			}
			if calls[0].deadline.Before(start.Add(1900*time.Millisecond)) || calls[0].deadline.After(time.Now().Add(2*time.Second)) {
				t.Fatalf("RPC did not carry the two-second budget: %+v", calls[0])
			}
		})
	}
}

func TestAuthEmailRecipientRejectsMalformedMailboxes(t *testing.T) {
	for _, tc := range []struct{ name, address string }{
		{"empty", ""}, {"display_name", "Recipient <recipient@example.invalid>"},
		{"leading_space", " recipient@example.invalid"}, {"trailing_space", "recipient@example.invalid "},
		{"header_injection", "recipient@example.invalid\r\nBcc: other@example.invalid"},
		{"nul", "recipient\x00@example.invalid"}, {"control", "recipient\t@example.invalid"},
		{"invalid_utf8", "recipient\xff@example.invalid"}, {"multiple", "a@example.invalid,b@example.invalid"},
		{"missing_domain", "recipient@"}, {"missing_local", "@example.invalid"},
		{"comment", "recipient@example.invalid (comment)"},
		{"long_local", strings.Repeat("a", 65) + "@example.invalid"},
		{"long_mailbox", "recipient@" + strings.Repeat("a", 245) + ".invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stub := &recipientClientStub{invoke: func(context.Context) (*authv1.GetEmailRecipientResponse, error) {
				return recipientEligible(tc.address), nil
			}}
			got, err := (&AuthEmailRecipient{client: stub}).ResolveCurrent(context.Background(), uuid.New())
			recipientAssertUnavailable(t, got, err)
			if len(stub.recorded()) != 1 {
				t.Fatal("malformed recipient triggered another RPC")
			}
		})
	}
}

func TestAuthEmailRecipientContextAndAdmission(t *testing.T) {
	t.Run("invalid_before_RPC", func(t *testing.T) {
		stub := &recipientClientStub{invoke: func(context.Context) (*authv1.GetEmailRecipientResponse, error) {
			t.Error("invalid request reached RPC")
			return nil, nil
		}}
		adapter := &AuthEmailRecipient{client: stub}
		got, err := adapter.ResolveCurrent(context.Background(), uuid.Nil)
		recipientAssertUnavailable(t, got, err)
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		got, err = adapter.ResolveCurrent(ctx, uuid.New())
		recipientAssertUnavailable(t, got, err)
		expired, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
		defer stop()
		got, err = adapter.ResolveCurrent(expired, uuid.New())
		recipientAssertUnavailable(t, got, err)
		for _, absent := range []*AuthEmailRecipient{nil, {}} {
			got, err := absent.ResolveCurrent(context.Background(), uuid.New())
			recipientAssertUnavailable(t, got, err)
			if err := absent.Close(); err != nil {
				t.Fatal(err)
			}
		}
		if len(stub.recorded()) != 0 {
			t.Fatal("preflight made an RPC")
		}
	})
	for _, callerEarlier := range []bool{false, true} {
		name := "configured_two_second_deadline"
		if callerEarlier {
			name = "earlier_caller_deadline"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
			defer cancel()
			if callerEarlier {
				cancel()
				ctx, cancel = context.WithTimeout(context.Background(), 120*time.Millisecond)
				defer cancel()
			}
			stub := &recipientClientStub{invoke: func(operation context.Context) (*authv1.GetEmailRecipientResponse, error) {
				<-operation.Done()
				// A late successful response must not turn an expired RPC into eligibility.
				return recipientEligible("recipient@example.invalid"), nil
			}}
			start := time.Now()
			got, err := (&AuthEmailRecipient{client: stub}).ResolveCurrent(ctx, uuid.New())
			recipientAssertUnavailable(t, got, err)
			elapsed := time.Since(start)
			calls := stub.recorded()
			if len(calls) != 1 {
				t.Fatalf("RPC calls = %d", len(calls))
			}
			if callerEarlier {
				deadline, _ := ctx.Deadline()
				if !calls[0].deadline.Equal(deadline) || elapsed > time.Second {
					t.Fatalf("caller deadline lost: elapsed=%s, deadline=%s", elapsed, calls[0].deadline)
				}
			} else if elapsed < 1900*time.Millisecond || elapsed > 4*time.Second {
				t.Fatalf("configured RPC budget not enforced: %s", elapsed)
			}
		})
	}
	t.Run("cancel_in_flight", func(t *testing.T) {
		entered := make(chan struct{})
		stub := &recipientClientStub{invoke: func(operation context.Context) (*authv1.GetEmailRecipientResponse, error) {
			close(entered)
			<-operation.Done()
			return nil, status.Error(codes.Canceled, recipientPrivateError)
		}}
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		type response struct {
			got entity.EmailRecipient
			err error
		}
		done := make(chan response, 1)
		go func() {
			got, err := (&AuthEmailRecipient{client: stub}).ResolveCurrent(ctx, uuid.New())
			done <- response{got, err}
		}()
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("RPC not entered")
		}
		cancel()
		select {
		case got := <-done:
			recipientAssertUnavailable(t, got.got, got.err)
		case <-time.After(time.Second):
			t.Fatal("RPC cancellation was not propagated")
		}
		if len(stub.recorded()) != 1 {
			t.Fatal("cancelled RPC retried")
		}
	})
}

// Synthetic trust material is minted in memory for loopback tests only.
type recipientTestPKI struct {
	ca    *x509.Certificate
	key   *ecdsa.PrivateKey
	roots *x509.CertPool
}

func recipientNewPKI(t *testing.T) recipientTestPKI {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Synthetic Recipient Test CA"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(ca)
	return recipientTestPKI{ca, key, pool}
}
func (p recipientTestPKI) certificate(t *testing.T, server bool, identity string) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "Synthetic Recipient Peer"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
	if server {
		template.DNSNames = []string{recipientTestServerName}
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	} else {
		uri, err := url.Parse(identity)
		if err != nil {
			t.Fatal(err)
		}
		template.URIs = []*url.URL{uri}
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, p.ca, key.Public(), p.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

type recipientAuthServer struct {
	authv1.UnimplementedNotificationRecipientServiceServer
	mu          sync.Mutex
	calls       []string
	identities  []string
	address     string
	unavailable bool
}

func (s *recipientAuthServer) GetEmailRecipient(ctx context.Context, request *authv1.GetEmailRecipientRequest) (*authv1.GetEmailRecipientResponse, error) {
	remote, ok := peer.FromContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing peer")
	}
	info, ok := remote.AuthInfo.(credentials.TLSInfo)
	if !ok || len(info.State.VerifiedChains) == 0 || len(info.State.VerifiedChains[0][0].URIs) != 1 || info.State.VerifiedChains[0][0].URIs[0].String() != recipientTestURI {
		return nil, status.Error(codes.PermissionDenied, "unapproved peer")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, request.GetUserId())
	s.identities = append(s.identities, info.State.VerifiedChains[0][0].URIs[0].String())
	if s.unavailable {
		return nil, status.Error(codes.Unavailable, recipientPrivateError)
	}
	return recipientEligible(s.address), nil
}
func (s *recipientAuthServer) snapshot() ([]string, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...), append([]string(nil), s.identities...)
}
func recipientStartServer(t *testing.T, pki recipientTestPKI, handler *recipientAuthServer) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	secure := &tls.Config{Certificates: []tls.Certificate{pki.certificate(t, true, "")}, ClientCAs: pki.roots, ClientAuth: tls.RequireAndVerifyClientCert, MinVersion: tls.VersionTLS12,
		VerifyConnection: func(state tls.ConnectionState) error {
			if len(state.VerifiedChains) == 0 || len(state.VerifiedChains[0][0].URIs) != 1 || state.VerifiedChains[0][0].URIs[0].String() != recipientTestURI {
				return errors.New("unapproved synthetic client identity")
			}
			return nil
		},
	}
	server := googlegrpc.NewServer(googlegrpc.Creds(credentials.NewTLS(secure)))
	authv1.RegisterNotificationRecipientServiceServer(server, handler)
	served := make(chan error, 1)
	go func() { served <- server.Serve(ln) }()
	t.Cleanup(func() {
		server.Stop()
		_ = ln.Close()
		select {
		case err := <-served:
			if err != nil && !errors.Is(err, googlegrpc.ErrServerStopped) {
				t.Errorf("loopback server: %v", err)
			}
		case <-time.After(time.Second):
			t.Error("loopback server did not stop")
		}
	})
	return ln.Addr().String()
}
func recipientClientTLS(t *testing.T, pki recipientTestPKI) *tls.Config {
	t.Helper()
	return &tls.Config{RootCAs: pki.roots, ServerName: recipientTestServerName, Certificates: []tls.Certificate{pki.certificate(t, false, recipientTestURI)}}
}

func TestAuthEmailRecipientMutualTLS(t *testing.T) {
	pki := recipientNewPKI(t)
	t.Run("authenticated_current_address_and_close", func(t *testing.T) {
		handler := &recipientAuthServer{address: "first@example.invalid"}
		target := recipientStartServer(t, pki, handler)
		cfg := recipientClientTLS(t, pki)
		adapter, err := NewAuthEmailRecipient(target, cfg)
		if err != nil {
			t.Fatal(err)
		}
		defer adapter.Close()
		if adapter.conn.GetState() != connectivity.Idle {
			t.Fatal("constructor eagerly started connection")
		}
		if cfg.MinVersion != 0 {
			t.Fatal("constructor mutated caller TLS configuration")
		}
		id := uuid.New()
		for _, address := range []string{"first@example.invalid", "current@example.invalid"} {
			handler.mu.Lock()
			handler.address = address
			handler.mu.Unlock()
			ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
			got, err := adapter.ResolveCurrent(ctx, id)
			cancel()
			if err != nil || got != (entity.EmailRecipient{Eligible: true, Address: address}) {
				t.Fatalf("live current recipient = %+v, %v", got, err)
			}
		}
		calls, identities := handler.snapshot()
		if len(calls) != 2 || len(identities) != 2 || calls[0] != id.String() || calls[1] != id.String() || identities[0] != recipientTestURI || identities[1] != recipientTestURI {
			t.Fatalf("authenticated RPC observations: calls=%v identities=%v", calls, identities)
		}
		if err := adapter.Close(); err != nil {
			t.Fatal(err)
		}
		got, err := adapter.ResolveCurrent(context.Background(), id)
		recipientAssertUnavailable(t, got, err)
		calls, _ = handler.snapshot()
		if len(calls) != 2 {
			t.Fatal("closed client reached server")
		}
	})
	for _, tc := range []struct {
		name   string
		mutate func(*tls.Config)
	}{
		{"wrong_server_name", func(c *tls.Config) { c.ServerName = "wrong.example.invalid" }},
		{"untrusted_server_CA", func(c *tls.Config) { c.RootCAs = x509.NewCertPool() }},
		{"missing_client_certificate", func(c *tls.Config) {
			c.Certificates = nil
			c.GetClientCertificate = func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &tls.Certificate{}, nil }
		}},
		{"wrong_client_URI", func(c *tls.Config) {
			c.Certificates = []tls.Certificate{pki.certificate(t, false, "spiffe://astracode.example.invalid/other-service")}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := &recipientAuthServer{address: "recipient@example.invalid"}
			target := recipientStartServer(t, pki, handler)
			cfg := recipientClientTLS(t, pki)
			tc.mutate(cfg)
			adapter, err := NewAuthEmailRecipient(target, cfg)
			if err != nil {
				t.Fatalf("lazy constructor should defer handshake rejection: %v", err)
			}
			defer adapter.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
			defer cancel()
			got, err := adapter.ResolveCurrent(ctx, uuid.New())
			recipientAssertUnavailable(t, got, err)
			calls, _ := handler.snapshot()
			if len(calls) != 0 {
				t.Fatal("unauthenticated transport reached application handler")
			}
		})
	}
	t.Run("server_unavailable_single_handler_call", func(t *testing.T) {
		handler := &recipientAuthServer{unavailable: true}
		target := recipientStartServer(t, pki, handler)
		adapter, err := NewAuthEmailRecipient(target, recipientClientTLS(t, pki))
		if err != nil {
			t.Fatal(err)
		}
		defer adapter.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer cancel()
		id := uuid.New()
		got, err := adapter.ResolveCurrent(ctx, id)
		recipientAssertUnavailable(t, got, err)
		calls, identities := handler.snapshot()
		if len(calls) != 1 || calls[0] != id.String() || len(identities) != 1 || identities[0] != recipientTestURI {
			t.Fatalf("Unavailable RPC retried or lost identity: calls=%v identities=%v", calls, identities)
		}
	})
}

func TestAuthEmailRecipientRejectsUnsafeConstructor(t *testing.T) {
	pki := recipientNewPKI(t)
	for _, tc := range []struct {
		name   string
		mutate func(*tls.Config)
	}{
		{"skip_verification", func(c *tls.Config) { c.InsecureSkipVerify = true }},
		{"missing_roots", func(c *tls.Config) { c.RootCAs = nil }},
		{"missing_name", func(c *tls.Config) { c.ServerName = " " }},
		{"missing_identity", func(c *tls.Config) { c.Certificates = nil }},
		{"obsolete_maximum_TLS", func(c *tls.Config) { c.MaxVersion = tls.VersionTLS11 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := recipientClientTLS(t, pki)
			tc.mutate(cfg)
			adapter, err := NewAuthEmailRecipient("127.0.0.1:1", cfg)
			if adapter != nil || err != domain.ErrUnapproved {
				if adapter != nil {
					_ = adapter.Close()
				}
				t.Fatalf("unsafe constructor = %v, %v", adapter, err)
			}
		})
	}
	if adapter, err := NewAuthEmailRecipient("127.0.0.1:1", nil); adapter != nil || err != domain.ErrUnapproved {
		t.Fatal("nil TLS configuration was accepted")
	}
	if adapter, err := NewAuthEmailRecipient("", recipientClientTLS(t, pki)); adapter != nil || err != domain.ErrUnavailable {
		if adapter != nil {
			_ = adapter.Close()
		}
		t.Fatalf("empty target error not sanitized: %v", err)
	}
}
