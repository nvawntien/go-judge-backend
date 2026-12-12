package grpc

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"math/big"
	"net"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"go-judge-system/pkg/metrics"
	submissionv1 "go-judge-system/pkg/pb/submission/v1"
	"go-judge-system/services/submission/internal/application/usecase/revieweligibility"

	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
)

const problemIdentity = "spiffe://astracode.test/problem"

var observedAt = time.Date(2026, 12, 12, 3, 4, 5, 123456789, time.UTC)

type solveReader func(context.Context, revieweligibility.Request) (revieweligibility.Observation, error)

func (read solveReader) Observe(ctx context.Context, req revieweligibility.Request) (revieweligibility.Observation, error) {
	return read(ctx, req)
}

func solveRequest() *submissionv1.ReviewSolveRequest {
	return &submissionv1.ReviewSolveRequest{
		RequestId:  "af000000-0000-4000-8000-000000000001",
		AuthorId:   "af000000-0000-4000-8000-000000000002",
		ReviewId:   "af000000-0000-4000-8000-000000000003",
		RevisionId: "af000000-0000-4000-8000-000000000004",
		Purpose:    revieweligibility.Purpose,
	}
}

func solveTLS(t *testing.T) (*tls.Config, func(string) *tls.Config) {
	t.Helper()
	key := func() *ecdsa.PrivateKey {
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k
	}
	issue := func(cert, parent *x509.Certificate, subject, signer *ecdsa.PrivateKey) []byte {
		der, err := x509.CreateCertificate(rand.Reader, cert, parent, &subject.PublicKey, signer)
		if err != nil {
			t.Fatal(err)
		}
		return der
	}
	rootKey := key()
	ca := &x509.Certificate{
		SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	root, err := x509.ParseCertificate(issue(ca, ca, rootKey, rootKey))
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(root)
	serial := int64(1)
	leaf := func(identity string) tls.Certificate {
		serial++
		cert := &x509.Certificate{
			SerialNumber: big.NewInt(serial), NotBefore: ca.NotBefore, NotAfter: ca.NotAfter,
			KeyUsage: x509.KeyUsageDigitalSignature,
		}
		if identity == "" {
			cert.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
			cert.IPAddresses = []net.IP{net.IPv4(127, 0, 0, 1)}
		} else {
			cert.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
			uri, err := url.Parse(identity)
			if err != nil {
				t.Fatal(err)
			}
			cert.URIs = []*url.URL{uri}
		}
		k := key()
		return tls.Certificate{Certificate: [][]byte{issue(cert, root, k, rootKey)}, PrivateKey: k}
	}
	server := &tls.Config{
		MinVersion: tls.VersionTLS12, ClientAuth: tls.RequireAndVerifyClientCert,
		ClientCAs: roots, Certificates: []tls.Certificate{leaf("")},
	}
	return server, func(identity string) *tls.Config {
		cfg := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots}
		if identity != "" {
			cfg.Certificates = []tls.Certificate{leaf(identity)}
		}
		return cfg
	}
}

func serveSolves(t *testing.T, s *ReviewSolveServer) string {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Serve(lis) }()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := s.Stop(ctx); err != nil && !errors.Is(err, context.DeadlineExceeded) {
			t.Error(err)
		}
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-ctx.Done():
			t.Error("Serve did not exit")
		}
	})
	return lis.Addr().String()
}

func solveConn(t *testing.T, addr string, creds credentials.TransportCredentials) *googlegrpc.ClientConn {
	t.Helper()
	conn, err := googlegrpc.NewClient(addr, googlegrpc.WithTransportCredentials(creds), googlegrpc.WithDisableRetry())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestReviewSolveServerMTLS(t *testing.T) {
	transport, clientTLS := solveTLS(t)
	_, untrustedTLS := solveTLS(t)
	var reads atomic.Int32
	reader := solveReader(func(_ context.Context, req revieweligibility.Request) (revieweligibility.Observation, error) {
		switch reads.Add(1) {
		case 1:
			return revieweligibility.Observation{Request: req, ObservedAt: observedAt}, nil
		case 2:
			return revieweligibility.Observation{Request: req, DistinctAccepted: 5, ObservedAt: observedAt}, nil
		default:
			return revieweligibility.Observation{}, errors.New("synthetic database detail")
		}
	})
	log, entries := observer.New(zap.InfoLevel)
	registry := metrics.New("submission-service")
	server, err := NewReviewSolveServer(transport, revieweligibility.New(reader), problemIdentity, zap.New(log), registry)
	if err != nil {
		t.Fatal(err)
	}
	addr := serveSolves(t, server)
	badTrust := clientTLS(problemIdentity)
	badTrust.Certificates = untrustedTLS(problemIdentity).Certificates
	for _, tc := range []struct {
		name  string
		creds credentials.TransportCredentials
		code  codes.Code
	}{
		{"wrong URI before validation", credentials.NewTLS(clientTLS(problemIdentity + "-other")), codes.PermissionDenied},
		{"no client certificate", credentials.NewTLS(clientTLS("")), codes.Unavailable},
		{"untrusted client certificate", credentials.NewTLS(badTrust), codes.Unavailable},
		{"plaintext", insecure.NewCredentials(), codes.Unavailable},
		{"authorized malformed input", credentials.NewTLS(clientTLS(problemIdentity)), codes.InvalidArgument},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := submissionv1.NewReviewSolveServiceClient(solveConn(t, addr, tc.creds))
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			ctx = metadata.AppendToOutgoingContext(ctx, "x-user-id", solveRequest().GetAuthorId(), "x-workload-uri", problemIdentity)
			got, err := client.ObserveSolves(ctx, &submissionv1.ReviewSolveRequest{})
			if status.Code(err) != tc.code || got != nil || reads.Load() != 0 {
				t.Fatalf("response = %v, code = %v, reads = %d", got, status.Code(err), reads.Load())
			}
		})
	}
	conn := solveConn(t, addr, credentials.NewTLS(clientTLS(problemIdentity)))
	client := submissionv1.NewReviewSolveServiceClient(conn)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	for _, count := range []int64{0, 5} {
		req := solveRequest()
		got, err := client.ObserveSolves(ctx, req)
		if err != nil || !proto.Equal(got.GetOriginalRequest(), req) || got.GetDistinctAccepted() != count ||
			!got.GetObservedAt().AsTime().Equal(observedAt) {
			t.Fatalf("count %d: response = %v, error = %v", count, got, err)
		}
	}
	got, err := client.ObserveSolves(ctx, solveRequest())
	if got != nil || status.Code(err) != codes.Unavailable || status.Convert(err).Message() != "solve observation not completed" {
		t.Fatalf("response = %v, error = %v", got, err)
	}
	for _, method := range []string{"/grpc.health.v1.Health/Check", "/auth.v1.PublicUserService/ResolvePublicUser", "/submission.v1.ReviewSolveService/Other"} {
		if err := conn.Invoke(ctx, method, solveRequest(), &submissionv1.ReviewSolveResponse{}); status.Code(err) != codes.Unimplemented {
			t.Fatalf("%s: %v", method, err)
		}
	}

	if count := entries.FilterMessage("RPC request completed").Len(); count != 5 {
		t.Fatalf("completion logs = %d, want 5", count)
	}
	families, err := registry.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var completed float64
	for _, family := range families {
		if family.GetName() == "astra_grpc_requests_total" {
			for _, sample := range family.GetMetric() {
				completed += sample.GetCounter().GetValue()
			}
		}
	}
	if completed != 5 {
		t.Fatalf("observed calls = %v, want 5", completed)
	}
}

func TestReviewSolveServerRPCTimeout(t *testing.T) {
	transport, clientTLS := solveTLS(t)
	budgets := make(chan time.Duration, 2)
	reader := solveReader(func(ctx context.Context, req revieweligibility.Request) (revieweligibility.Observation, error) {
		deadline, _ := ctx.Deadline()
		budgets <- time.Until(deadline)
		<-ctx.Done()
		return revieweligibility.Observation{Request: req, ObservedAt: observedAt}, nil
	})
	server, err := NewReviewSolveServer(transport, revieweligibility.New(reader), problemIdentity, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := submissionv1.NewReviewSolveServiceClient(solveConn(t, serveSolves(t, server), credentials.NewTLS(clientTLS(problemIdentity))))
	for _, tc := range []struct{ client, limit time.Duration }{
		{4 * time.Second, 2 * time.Second},
		{300 * time.Millisecond, 300 * time.Millisecond},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), tc.client)
		got, err := client.ObserveSolves(ctx, solveRequest())
		cancel()
		if status.Code(err) != codes.DeadlineExceeded || got != nil {
			t.Fatalf("response = %v, error = %v", got, err)
		}
		select {
		case budget := <-budgets:
			if budget <= 0 || budget > tc.limit {
				t.Fatalf("reader budget %v exceeds limit %v", budget, tc.limit)
			}
		default:
			t.Fatal("reader was not reached")
		}
	}
}

func TestReviewSolveServerBoundedStop(t *testing.T) {
	transport, clientTLS := solveTLS(t)
	entered, release := make(chan struct{}), make(chan struct{})
	defer close(release)
	reader := solveReader(func(_ context.Context, req revieweligibility.Request) (revieweligibility.Observation, error) {
		close(entered)
		<-release
		return revieweligibility.Observation{Request: req, ObservedAt: observedAt}, nil
	})
	server, err := NewReviewSolveServer(transport, revieweligibility.New(reader), problemIdentity, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	client := submissionv1.NewReviewSolveServiceClient(solveConn(t, serveSolves(t, server), credentials.NewTLS(clientTLS(problemIdentity))))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	call := make(chan error, 1)
	go func() {
		_, err := client.ObserveSolves(ctx, solveRequest())
		call <- err
	}()
	select {
	case <-entered:
	case <-ctx.Done():
		t.Fatal("reader did not start")
	}
	stopCtx, finish := context.WithTimeout(ctx, 50*time.Millisecond)
	defer finish()
	if err := server.Stop(stopCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Stop = %v", err)
	}
	select {
	case err := <-call:
		if status.Code(err) != codes.Unavailable {
			t.Fatalf("interrupted RPC = %v", err)
		}
	case <-ctx.Done():
		t.Fatal("transport did not stop")
	}
}

func TestReviewSolveServerRejectsUnsafeTLS(t *testing.T) {
	transport, _ := solveTLS(t)
	source := revieweligibility.New(nil)
	for _, mutate := range []func(*tls.Config){
		func(c *tls.Config) { c.MinVersion = tls.VersionTLS11 },
		func(c *tls.Config) { c.ClientAuth = tls.RequireAnyClientCert },
		func(c *tls.Config) { c.ClientCAs = nil },
		func(c *tls.Config) { c.Certificates = nil },
		func(c *tls.Config) {
			c.GetConfigForClient = func(*tls.ClientHelloInfo) (*tls.Config, error) { return nil, nil }
		},
	} {
		cfg := transport.Clone()
		mutate(cfg)
		if _, err := NewReviewSolveServer(cfg, source, problemIdentity, nil, nil); err == nil {
			t.Fatal("accepted unsafe TLS configuration")
		}
	}
}
