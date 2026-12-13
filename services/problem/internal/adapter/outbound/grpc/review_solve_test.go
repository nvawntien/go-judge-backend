package grpc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"math"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	submissionv1 "go-judge-system/pkg/pb/submission/v1"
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
	"google.golang.org/protobuf/types/known/timestamppb"
)

type reviewSolveRPC func(context.Context, *submissionv1.ReviewSolveRequest) (*submissionv1.ReviewSolveResponse, error)

func (f reviewSolveRPC) ObserveSolves(ctx context.Context, req *submissionv1.ReviewSolveRequest, _ ...googlegrpc.CallOption) (*submissionv1.ReviewSolveResponse, error) {
	return f(ctx, req)
}

func TestSubmissionReviewSolveRejectsInvalidRequests(t *testing.T) {
	client := &SubmissionReviewSolve{client: reviewSolveRPC(func(context.Context, *submissionv1.ReviewSolveRequest) (*submissionv1.ReviewSolveResponse, error) {
		t.Fatal("invalid or canceled request reached Submission")
		return nil, nil
	})}
	for _, edit := range []func(*outbound.ReviewAuthorityRequest){
		func(r *outbound.ReviewAuthorityRequest) { r.RequestID = "" },
		func(r *outbound.ReviewAuthorityRequest) { r.AuthorID = uuid.Nil.String() },
		func(r *outbound.ReviewAuthorityRequest) { r.ReviewID = "urn:uuid:" + r.ReviewID },
		func(r *outbound.ReviewAuthorityRequest) { r.RevisionID = "A0EFB641-64B9-4565-A775-4D599B92BE42" },
		func(r *outbound.ReviewAuthorityRequest) { r.Purpose = "other" },
	} {
		req := authorityReq()
		edit(&req)
		if got, err := client.ObserveSolves(t.Context(), req); err != reviewlifecycle.ErrUnavailable || got != (outbound.ReviewSolveObservation{}) {
			t.Fatalf("invalid request returned %v, %v", got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := client.ObserveSolves(ctx, authorityReq()); err != context.Canceled {
		t.Fatalf("canceled request error = %v", err)
	}
}

func TestSubmissionReviewSolveRejectsInvalidObservations(t *testing.T) {
	tests := []struct {
		name string
		edit func(*submissionv1.ReviewSolveResponse)
	}{
		{"missing echo", func(r *submissionv1.ReviewSolveResponse) { r.OriginalRequest = nil }},
		{"wrong request", func(r *submissionv1.ReviewSolveResponse) { r.OriginalRequest.RequestId = uuid.NewString() }},
		{"wrong author", func(r *submissionv1.ReviewSolveResponse) { r.OriginalRequest.AuthorId = uuid.NewString() }},
		{"wrong review", func(r *submissionv1.ReviewSolveResponse) { r.OriginalRequest.ReviewId = uuid.NewString() }},
		{"wrong revision", func(r *submissionv1.ReviewSolveResponse) { r.OriginalRequest.RevisionId = uuid.NewString() }},
		{"wrong purpose", func(r *submissionv1.ReviewSolveResponse) { r.OriginalRequest.Purpose = "other" }},
		{"negative count", func(r *submissionv1.ReviewSolveResponse) { r.DistinctAccepted = -1 }},
		{"missing timestamp", func(r *submissionv1.ReviewSolveResponse) { r.ObservedAt = nil }},
		{"zero time", func(r *submissionv1.ReviewSolveResponse) { r.ObservedAt = timestamppb.New(time.Time{}) }},
		{"invalid seconds", func(r *submissionv1.ReviewSolveResponse) { r.ObservedAt.Seconds = 253402300800 }},
		{"invalid nanos", func(r *submissionv1.ReviewSolveResponse) { r.ObservedAt.Nanos = -1 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := &SubmissionReviewSolve{client: reviewSolveRPC(func(_ context.Context, req *submissionv1.ReviewSolveRequest) (*submissionv1.ReviewSolveResponse, error) {
				response := &submissionv1.ReviewSolveResponse{OriginalRequest: req, ObservedAt: timestamppb.Now()}
				tt.edit(response)
				return response, nil
			})}
			if got, err := client.ObserveSolves(t.Context(), authorityReq()); err != reviewlifecycle.ErrUnavailable || got != (outbound.ReviewSolveObservation{}) {
				t.Fatalf("invalid response returned %v, %v", got, err)
			}
		})
	}
}

func TestSubmissionReviewSolveDeadlineAndCancellation(t *testing.T) {
	for _, tt := range []struct {
		name   string
		budget time.Duration
	}{
		{"two second ceiling", time.Minute},
		{"earlier caller deadline", time.Second},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), tt.budget)
			defer cancel()
			start := time.Now()
			client := &SubmissionReviewSolve{client: reviewSolveRPC(func(rpcCtx context.Context, req *submissionv1.ReviewSolveRequest) (*submissionv1.ReviewSolveResponse, error) {
				deadline, ok := rpcCtx.Deadline()
				parentDeadline, _ := ctx.Deadline()
				earliest := start.Add(2 * time.Second)
				latest := time.Now().Add(2 * time.Second)
				if parentDeadline.Before(earliest) {
					earliest = parentDeadline
				}
				if parentDeadline.Before(latest) {
					latest = parentDeadline
				}
				if !ok || deadline.Before(earliest) || deadline.After(latest) {
					t.Fatalf("unexpected RPC deadline %v for caller deadline %v", deadline, parentDeadline)
				}
				cancel()
				return &submissionv1.ReviewSolveResponse{OriginalRequest: req, ObservedAt: timestamppb.Now()}, nil
			})}
			if got, err := client.ObserveSolves(ctx, authorityReq()); err != context.Canceled || got != (outbound.ReviewSolveObservation{}) {
				t.Fatalf("late response returned %v, %v", got, err)
			}
		})
	}
}

func TestNewSubmissionReviewSolveRejectsUnverifiedTLS(t *testing.T) {
	valid := &tls.Config{
		RootCAs:      x509.NewCertPool(),
		ServerName:   "submission.review.test",
		Certificates: []tls.Certificate{{}},
	}
	check := func(target string, cfg *tls.Config) {
		t.Helper()
		if client, err := NewSubmissionReviewSolveWithObservability(target, cfg, nil, nil); client != nil || err != reviewlifecycle.ErrUnavailable {
			t.Fatalf("invalid TLS configuration returned client=%v, error=%v", client != nil, err)
		}
	}
	check("submission.review.test:443", nil)
	check("", valid)
	for _, edit := range []func(*tls.Config){
		func(c *tls.Config) { c.InsecureSkipVerify = true },
		func(c *tls.Config) { c.RootCAs = nil },
		func(c *tls.Config) { c.ServerName = " " },
		func(c *tls.Config) { c.Certificates = nil },
		func(c *tls.Config) { c.MaxVersion = tls.VersionTLS11 },
	} {
		cfg := valid.Clone()
		edit(cfg)
		check("submission.review.test:443", cfg)
	}
}

type reviewSolveTestServer struct {
	submissionv1.UnimplementedReviewSolveServiceServer
	calls         atomic.Int32
	correlationID string
	stamp         time.Time
}

func (s *reviewSolveTestServer) ObserveSolves(ctx context.Context, req *submissionv1.ReviewSolveRequest) (*submissionv1.ReviewSolveResponse, error) {
	call := s.calls.Add(1)
	md, _ := metadata.FromIncomingContext(ctx)
	if ids := md.Get("x-request-id"); len(ids) != 1 || ids[0] != s.correlationID {
		return nil, status.Error(codes.Internal, "missing correlation")
	}
	switch call {
	case 1:
		return &submissionv1.ReviewSolveResponse{OriginalRequest: req, ObservedAt: timestamppb.New(s.stamp)}, nil
	case 2:
		return &submissionv1.ReviewSolveResponse{OriginalRequest: req, DistinctAccepted: math.MaxInt64, ObservedAt: timestamppb.New(s.stamp)}, nil
	default:
		return nil, status.Error(codes.Unavailable, "private downstream diagnostic")
	}
}

func TestSubmissionReviewSolveMutualTLS(t *testing.T) {
	roots, serverCert, clientCert := reviewAccountTLSFixture(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := googlegrpc.NewServer(googlegrpc.Creds(credentials.NewTLS(&tls.Config{
		MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{serverCert},
		ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots,
	})))
	service := &reviewSolveTestServer{
		correlationID: uuid.NewString(),
		stamp:         time.Date(2026, 12, 12, 5, 0, 0, 123456789, time.UTC),
	}
	submissionv1.RegisterReviewSolveServiceServer(server, service)
	serveDone := make(chan struct{})
	go func() { defer close(serveDone); _ = server.Serve(listener) }()
	t.Cleanup(func() { server.Stop(); _ = listener.Close(); <-serveDone })

	logs, observedLogs := observer.New(zap.InfoLevel)
	cfg := &tls.Config{
		RootCAs: roots, ServerName: "auth.review.test", Certificates: []tls.Certificate{clientCert},
	}
	target := listener.Addr().String()
	client, err := NewSubmissionReviewSolveWithObservability(target, cfg, zap.New(logs), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
	})

	ctx := requestctx.WithCorrelation(t.Context(), service.correlationID, "internal_generated")
	req := authorityReq()
	for _, count := range []int64{0, math.MaxInt64} {
		want := outbound.ReviewSolveObservation{Request: req, DistinctAccepted: count, ObservedAt: service.stamp}
		if got, err := client.ObserveSolves(ctx, req); err != nil || got != want {
			t.Fatalf("observation = %v, %v, want %v", got, err, want)
		}
	}
	if got, err := client.ObserveSolves(ctx, req); err != reviewlifecycle.ErrUnavailable || got != (outbound.ReviewSolveObservation{}) {
		t.Fatalf("unavailable RPC returned %v, %v", got, err)
	}
	entries := observedLogs.All()
	if len(entries) != 3 {
		t.Fatalf("RPC observability entries = %d, want 3", len(entries))
	}
	if strings.Contains(entries[2].Message, "private downstream diagnostic") {
		t.Fatal("private RPC error leaked into the log message")
	}
	for _, field := range entries[2].Context {
		if strings.Contains(field.String, "private downstream diagnostic") {
			t.Fatal("private RPC error leaked into a log field")
		}
	}

	for _, tt := range []struct {
		name string
		edit func(*tls.Config)
	}{
		{"wrong server identity", func(c *tls.Config) { c.ServerName = "wrong.review.test" }},
		{"untrusted server root", func(c *tls.Config) { c.RootCAs = x509.NewCertPool() }},
		{"missing client certificate", func(c *tls.Config) { c.Certificates = []tls.Certificate{{}} }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			bad := cfg.Clone()
			tt.edit(bad)
			client, err := NewSubmissionReviewSolveWithObservability(target, bad, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = client.Close() })
			if got, err := client.ObserveSolves(ctx, req); err != reviewlifecycle.ErrUnavailable || got != (outbound.ReviewSolveObservation{}) {
				t.Fatalf("failed TLS returned %v, %v", got, err)
			}
		})
	}
	if got := service.calls.Load(); got != 3 {
		t.Fatalf("server received %d calls, want 3", got)
	}
}
