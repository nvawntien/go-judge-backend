package grpc

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"github.com/google/uuid"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/pkg/requestctx"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
	"math/big"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type reviewRPC func(context.Context, *authv1.ReviewAccountRequest) (*authv1.ReviewAccountResponse, error)

func (f reviewRPC) ObserveAccount(c context.Context, r *authv1.ReviewAccountRequest, _ ...googlegrpc.CallOption) (*authv1.ReviewAccountResponse, error) {
	return f(c, r)
}
func authorityReq() outbound.ReviewAuthorityRequest {
	return outbound.ReviewAuthorityRequest{RequestID: uuid.NewString(), AuthorID: uuid.NewString(), ReviewID: uuid.NewString(), RevisionID: uuid.NewString(), Purpose: outbound.ReviewAdmissionPurpose}
}
func TestAuthReviewAccountBindingAndTime(t *testing.T) {
	req := authorityReq()
	stamp := time.Date(2026, 12, 12, 5, 0, 0, 123456789, time.UTC)
	calls := 0
	a := &AuthReviewAccount{client: reviewRPC(func(_ context.Context, r *authv1.ReviewAccountRequest) (*authv1.ReviewAccountResponse, error) {
		calls++
		return &authv1.ReviewAccountResponse{OriginalRequest: r, Eligible: calls == 1, ObservedAt: timestamppb.New(stamp)}, nil
	})}
	for _, want := range []bool{true, false} {
		r, e := a.ObserveAccount(t.Context(), req)
		if e != nil || r.Request != req || r.Eligible != want || r.ObservedAt != stamp {
			t.Fatal("observation changed")
		}
	}
	if calls != 2 {
		t.Fatal("cached authority")
	}
}
func TestAuthReviewAccountRejectsFailedOrMismatchedObservation(t *testing.T) {
	for _, name := range []string{"nil", "request", "author", "review", "revision", "purpose", "noncanonical", "time missing", "time zero", "time range", "nanos", "unavailable", "denied"} {
		t.Run(name, func(t *testing.T) {
			a := &AuthReviewAccount{client: reviewRPC(func(_ context.Context, r *authv1.ReviewAccountRequest) (*authv1.ReviewAccountResponse, error) {
				response := &authv1.ReviewAccountResponse{OriginalRequest: proto.Clone(r).(*authv1.ReviewAccountRequest), ObservedAt: timestamppb.Now()}
				switch name {
				case "nil":
					return nil, nil
				case "request":
					response.OriginalRequest.RequestId = uuid.NewString()
				case "author":
					response.OriginalRequest.AuthorId = uuid.NewString()
				case "review":
					response.OriginalRequest.ReviewId = uuid.NewString()
				case "revision":
					response.OriginalRequest.RevisionId = uuid.NewString()
				case "purpose":
					response.OriginalRequest.Purpose = "other"
				case "noncanonical":
					response.OriginalRequest.AuthorId = strings.ToUpper(r.AuthorId)
				case "time missing":
					response.ObservedAt = nil
				case "time zero":
					response.ObservedAt = timestamppb.New(time.Time{})
				case "time range":
					response.ObservedAt.Seconds = 253402300800
				case "nanos":
					response.ObservedAt.Nanos = -1
				case "unavailable":
					return nil, errors.New("private-cause")
				case "denied":
					return nil, status.Error(codes.PermissionDenied, "private-cause")
				}
				return response, nil
			})}
			r, e := a.ObserveAccount(t.Context(), authorityReq())
			if e != reviewlifecycle.ErrUnavailable || r != (outbound.ReviewAccountObservation{}) {
				t.Fatal("failure became authoritative denial")
			}
		})
	}
}
func TestAuthReviewAccountInvalidInputAndTLS(t *testing.T) {
	a := &AuthReviewAccount{client: reviewRPC(func(context.Context, *authv1.ReviewAccountRequest) (*authv1.ReviewAccountResponse, error) {
		t.Fatal("invalid input called authority")
		return nil, nil
	})}
	for _, edit := range []func(*outbound.ReviewAuthorityRequest){func(r *outbound.ReviewAuthorityRequest) { r.RequestID = "" }, func(r *outbound.ReviewAuthorityRequest) { r.AuthorID = uuid.Nil.String() }, func(r *outbound.ReviewAuthorityRequest) { r.ReviewID = "bad" }, func(r *outbound.ReviewAuthorityRequest) { r.RevisionID = "urn:uuid:" + r.RevisionID }, func(r *outbound.ReviewAuthorityRequest) { r.Purpose = "other" }} {
		req := authorityReq()
		edit(&req)
		if _, e := a.ObserveAccount(t.Context(), req); e != reviewlifecycle.ErrUnavailable {
			t.Fatal("invalid binding accepted")
		}
	}
	for _, cfg := range []*tls.Config{nil, {}, {InsecureSkipVerify: true}, {RootCAs: x509.NewCertPool(), ServerName: "auth.test"}, {RootCAs: x509.NewCertPool(), ServerName: "auth.test", Certificates: []tls.Certificate{{}}, MinVersion: tls.VersionTLS13, MaxVersion: tls.VersionTLS12}} {
		if a, e := NewAuthReviewAccount("auth.test:443", cfg); a != nil || e != reviewlifecycle.ErrUnavailable {
			t.Fatal("insecure configuration accepted")
		}
	}
}
func TestAuthReviewAccountCancellationAndBudget(t *testing.T) {
	for _, earlier := range []bool{false, true} {
		t.Run(map[bool]string{false: "two seconds", true: "earlier"}[earlier], func(t *testing.T) {
			ctx := context.Background()
			if earlier {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 20*time.Millisecond)
				defer cancel()
			}
			a := &AuthReviewAccount{client: reviewRPC(func(c context.Context, r *authv1.ReviewAccountRequest) (*authv1.ReviewAccountResponse, error) {
				d, ok := c.Deadline()
				if !ok || time.Until(d) > 2*time.Second {
					t.Fatal("unbounded RPC")
				}
				if p, ok := ctx.Deadline(); ok && d.After(p) {
					t.Fatal("extended caller budget")
				}
				<-c.Done()
				return &authv1.ReviewAccountResponse{OriginalRequest: r, ObservedAt: timestamppb.Now()}, nil
			})}
			r, e := a.ObserveAccount(ctx, authorityReq())
			if !errors.Is(e, context.DeadlineExceeded) || r != (outbound.ReviewAccountObservation{}) {
				t.Fatal("late success accepted")
			}
		})
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &AuthReviewAccount{client: reviewRPC(func(_ context.Context, r *authv1.ReviewAccountRequest) (*authv1.ReviewAccountResponse, error) {
		cancel()
		return &authv1.ReviewAccountResponse{OriginalRequest: r, ObservedAt: timestamppb.Now()}, nil
	})}
	r, e := a.ObserveAccount(ctx, authorityReq())
	if !errors.Is(e, context.Canceled) || r != (outbound.ReviewAccountObservation{}) {
		t.Fatal("canceled success accepted")
	}
}

type observedReviewAccountServer struct {
	authv1.UnimplementedReviewAccountServiceServer
	requestID atomic.Value
}

func (s *observedReviewAccountServer) ObserveAccount(ctx context.Context, req *authv1.ReviewAccountRequest) (*authv1.ReviewAccountResponse, error) {
	md, _ := metadata.FromIncomingContext(ctx)
	ids := md.Get("x-request-id")
	if len(ids) == 1 {
		s.requestID.Store(ids[0])
	}
	return nil, status.Error(codes.Internal, "private downstream diagnostic")
}

func reviewAccountTLSFixture(t *testing.T) (*x509.CertPool, tls.Certificate, tls.Certificate) {
	t.Helper()
	now := time.Now()
	caPublic, caKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal("generate TLS fixture authority")
	}
	caTemplate := &x509.Certificate{SerialNumber: big.NewInt(51), Subject: pkix.Name{CommonName: "review account fixture CA"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, caPublic, caKey)
	if err != nil {
		t.Fatal("create TLS fixture authority")
	}
	ca, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal("parse TLS fixture authority")
	}
	issue := func(serial int64, client bool) tls.Certificate {
		public, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal("generate TLS fixture key")
		}
		usage := x509.ExtKeyUsageServerAuth
		template := &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "review account fixture"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
		if client {
			usage = x509.ExtKeyUsageClientAuth
		} else {
			template.DNSNames = []string{"auth.review.test"}
		}
		template.ExtKeyUsage = []x509.ExtKeyUsage{usage}
		der, err := x509.CreateCertificate(rand.Reader, template, ca, public, caKey)
		if err != nil {
			t.Fatal("create TLS fixture certificate")
		}
		return tls.Certificate{Certificate: [][]byte{der, caDER}, PrivateKey: key}
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	return roots, issue(52, false), issue(53, true)
}

func TestAuthReviewAccountTLSObservabilityPropagatesAndSanitizes(t *testing.T) {
	roots, serverCert, clientCert := reviewAccountTLSFixture(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal("listen for TLS fixture")
	}
	server := googlegrpc.NewServer(googlegrpc.Creds(credentials.NewTLS(&tls.Config{
		MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{serverCert},
		ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots,
	})))
	service := &observedReviewAccountServer{}
	authv1.RegisterReviewAccountServiceServer(server, service)
	serveDone := make(chan struct{})
	go func() { defer close(serveDone); _ = server.Serve(listener) }()
	t.Cleanup(func() { server.Stop(); _ = listener.Close(); <-serveDone })
	logs, observedLogs := observer.New(zap.InfoLevel)
	client, err := NewAuthReviewAccountWithObservability(listener.Addr().String(), &tls.Config{
		MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "auth.review.test",
		Certificates: []tls.Certificate{clientCert},
	}, zap.New(logs), nil)
	if err != nil {
		t.Fatal("create validated observable Auth client")
	}
	t.Cleanup(func() { _ = client.Close() })
	requestID := uuid.NewString()
	ctx := requestctx.WithCorrelation(context.Background(), requestID, "internal_generated")
	if _, err := client.ObserveAccount(ctx, authorityReq()); err != reviewlifecycle.ErrUnavailable {
		t.Fatalf("private RPC failure was not sanitized: %v", err)
	}
	if got, ok := service.requestID.Load().(string); !ok || got != requestID {
		t.Fatalf("outgoing correlation metadata = %q, want supplied request ID", got)
	}
	entries := observedLogs.All()
	if len(entries) != 1 {
		t.Fatalf("observability entries = %d, want one", len(entries))
	}
	for _, field := range entries[0].Context {
		if strings.Contains(field.String, "private downstream diagnostic") {
			t.Fatal("private RPC error leaked into observability")
		}
	}
}
