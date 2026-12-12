package grpc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	problemv1 "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/services/problem/internal/domain/reviewdigest"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const digestTestIdentity = "spiffe://astracode.test/notification"
const digestTestRequestID = "bf40782d-f4d5-42a1-aa39-a33722631415"

var digestTestNow = time.Date(2026, 12, 9, 2, 5, 0, 123456789, time.UTC)

type digestTestClock struct{ now time.Time }

func (c digestTestClock) Now() time.Time { return c.now }

type digestClockFunc func() time.Time

func (f digestClockFunc) Now() time.Time { return f() }

type digestUseCaseFunc func(context.Context, string, reviewdigest.Instant, string) (reviewdigest.Snapshot, error)

func (f digestUseCaseFunc) Execute(ctx context.Context, request string, due reviewdigest.Instant, caller string) (reviewdigest.Snapshot, error) {
	return f(ctx, request, due, caller)
}

func digestTestSnapshot() reviewdigest.Snapshot {
	return reviewdigest.Snapshot{
		ID:           "d6109723-aa7e-46a1-a361-8cbef77e3546",
		ObservedAt:   reviewdigest.NewInstant(digestTestNow),
		ExpiresAt:    reviewdigest.NewInstant(time.Date(2026, 12, 9, 2, 15, 0, 0, time.UTC)),
		ProblemCount: 17,
		QuizCount:    23,
	}
}

func digestTestRequest() *problemv1.GetWaitingReviewCountsRequest {
	return &problemv1.GetWaitingReviewCountsRequest{RequestId: digestTestRequestID, DueAt: timestamppb.New(time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC))}
}

func digestTestServer(t *testing.T, usecase digestUseCaseFunc) *ReviewDigestServer {
	t.Helper()
	if usecase == nil {
		usecase = func(context.Context, string, reviewdigest.Instant, string) (reviewdigest.Snapshot, error) {
			return digestTestSnapshot(), nil
		}
	}
	server, err := NewReviewDigestServer(usecase, digestTestIdentity, 1, digestTestClock{digestTestNow})
	if err != nil {
		t.Fatal(err)
	}
	return server
}

// This is intentionally synthetic peer evidence for direct adapter unit tests.
// TestReviewDigestPrivateServerConformance separately prepares real handshakes.
func digestTestTLSContext(ctx context.Context, identity string) context.Context {
	uri, _ := url.Parse(identity)
	leaf := &x509.Certificate{Raw: []byte("unit-only-leaf"), URIs: []*url.URL{uri}, NotBefore: digestTestNow.Add(-time.Hour), NotAfter: digestTestNow.Add(time.Hour), ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	return peer.NewContext(ctx, &peer.Peer{AuthInfo: credentials.TLSInfo{State: tls.ConnectionState{HandshakeComplete: true, Version: tls.VersionTLS13, PeerCertificates: []*x509.Certificate{leaf}, VerifiedChains: [][]*x509.Certificate{{leaf}}}}})
}

func requireDigestCode(t *testing.T, err error, want codes.Code) {
	t.Helper()
	if status.Code(err) != want {
		t.Fatalf("code = %v, want %v; error = %v", status.Code(err), want, err)
	}
}

func TestReviewDigestServerConfiguration(t *testing.T) {
	usecase := digestUseCaseFunc(func(context.Context, string, reviewdigest.Instant, string) (reviewdigest.Snapshot, error) {
		return digestTestSnapshot(), nil
	})
	for _, tc := range []struct {
		name, identity string
		capacity       int
		usecase        ReviewDigestUseCase
		clock          reviewdigest.Clock
	}{
		{"empty identity", "", 1, usecase, digestTestClock{digestTestNow}},
		{"relative identity", "notification", 1, usecase, digestTestClock{digestTestNow}},
		{"query identity", digestTestIdentity + "?role=notification", 1, usecase, digestTestClock{digestTestNow}},
		{"unbounded capacity", digestTestIdentity, 0, usecase, digestTestClock{digestTestNow}},
		{"negative capacity", digestTestIdentity, -1, usecase, digestTestClock{digestTestNow}},
		{"excessive capacity", digestTestIdentity, maxReviewDigestAdmission + 1, usecase, digestTestClock{digestTestNow}},
		{"missing usecase", digestTestIdentity, 1, nil, digestTestClock{digestTestNow}},
		{"missing clock", digestTestIdentity, 1, usecase, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := NewReviewDigestServer(tc.usecase, tc.identity, tc.capacity, tc.clock); err == nil {
				t.Fatal("invalid trusted configuration accepted")
			}
		})
	}
}

func TestReviewDigestServerAuthentication(t *testing.T) {
	var entered atomic.Int32
	server := digestTestServer(t, func(context.Context, string, reviewdigest.Instant, string) (reviewdigest.Snapshot, error) {
		entered.Add(1)
		return digestTestSnapshot(), nil
	})
	for _, tc := range []struct {
		name string
		ctx  context.Context
		code codes.Code
	}{
		{"absent peer", context.Background(), codes.Unauthenticated},
		{"metadata impersonation", metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-workload-id", digestTestIdentity, "x-user-role", "notification")), codes.Unauthenticated},
		{"wrong verified identity", digestTestTLSContext(context.Background(), "spiffe://astracode.test/problem"), codes.PermissionDenied},
		{"correct verified identity", digestTestTLSContext(context.Background(), digestTestIdentity), codes.OK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := server.GetWaitingReviewCounts(tc.ctx, digestTestRequest())
			requireDigestCode(t, err, tc.code)
		})
	}
	if entered.Load() != 1 {
		t.Fatalf("application calls = %d, want only the authorized call", entered.Load())
	}
	for _, tc := range []struct {
		name string
		edit func(*tls.ConnectionState)
	}{
		{"unverified", func(s *tls.ConnectionState) { s.VerifiedChains = nil }},
		{"wrong verified leaf", func(s *tls.ConnectionState) {
			s.VerifiedChains = [][]*x509.Certificate{{{Raw: []byte("another-leaf")}}}
		}},
		{"expired leaf", func(s *tls.ConnectionState) { s.PeerCertificates[0].NotAfter = digestTestNow.Add(-time.Second) }},
		{"future leaf", func(s *tls.ConnectionState) { s.PeerCertificates[0].NotBefore = digestTestNow.Add(time.Second) }},
		{"server-only usage", func(s *tls.ConnectionState) {
			s.PeerCertificates[0].ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		}},
		{"handshake incomplete", func(s *tls.ConnectionState) { s.HandshakeComplete = false }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := digestTestTLSContext(context.Background(), digestTestIdentity)
			remote, _ := peer.FromContext(ctx)
			info := remote.AuthInfo.(credentials.TLSInfo)
			tc.edit(&info.State)
			_, err := server.GetWaitingReviewCounts(peer.NewContext(ctx, &peer.Peer{AuthInfo: info}), digestTestRequest())
			requireDigestCode(t, err, codes.Unauthenticated)
		})
	}
}

func TestReviewDigestServerValidation(t *testing.T) {
	server := digestTestServer(t, func(context.Context, string, reviewdigest.Instant, string) (reviewdigest.Snapshot, error) {
		t.Fatal("invalid request reached application")
		return reviewdigest.Snapshot{}, nil
	})
	for _, tc := range []struct {
		name string
		req  *problemv1.GetWaitingReviewCountsRequest
	}{
		{"nil request", nil},
		{"missing timestamp", &problemv1.GetWaitingReviewCountsRequest{RequestId: digestTestRequestID}},
		{"nanos too large", &problemv1.GetWaitingReviewCountsRequest{RequestId: digestTestRequestID, DueAt: &timestamppb.Timestamp{Seconds: 1796781600, Nanos: 1000000000}}},
		{"negative nanos", &problemv1.GetWaitingReviewCountsRequest{RequestId: digestTestRequestID, DueAt: &timestamppb.Timestamp{Seconds: 1796781600, Nanos: -1}}},
		{"seconds too large", &problemv1.GetWaitingReviewCountsRequest{RequestId: digestTestRequestID, DueAt: &timestamppb.Timestamp{Seconds: 253402300800}}},
		{"zero uuid", &problemv1.GetWaitingReviewCountsRequest{RequestId: "00000000-0000-0000-0000-000000000000", DueAt: digestTestRequest().DueAt}},
		{"uppercase uuid", &problemv1.GetWaitingReviewCountsRequest{RequestId: strings.ToUpper(digestTestRequestID), DueAt: digestTestRequest().DueAt}},
		{"malformed uuid", &problemv1.GetWaitingReviewCountsRequest{RequestId: "request", DueAt: digestTestRequest().DueAt}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := server.GetWaitingReviewCounts(digestTestTLSContext(context.Background(), digestTestIdentity), tc.req)
			requireDigestCode(t, err, codes.InvalidArgument)
		})
	}
}

func TestReviewDigestServerNativePrecision(t *testing.T) {
	server := digestTestServer(t, func(_ context.Context, request string, due reviewdigest.Instant, caller string) (reviewdigest.Snapshot, error) {
		if request != digestTestRequestID || caller != digestTestIdentity || due.Seconds != digestTestRequest().DueAt.Seconds || due.Nanos != 0 {
			t.Fatal("native request or authenticated caller changed")
		}
		return digestTestSnapshot(), nil
	})
	response, err := server.GetWaitingReviewCounts(digestTestTLSContext(context.Background(), digestTestIdentity), digestTestRequest())
	if err != nil {
		t.Fatal(err)
	}
	if response.ObservedAt.Nanos != 123456789 || response.SnapshotId != digestTestSnapshot().ID || response.ProblemCount != 17 || response.QuizCount != 23 {
		t.Fatal("exact native evidence changed at wire boundary")
	}
}

func TestReviewDigestServerExactMaximum(t *testing.T) {
	server := digestTestServer(t, func(context.Context, string, reviewdigest.Instant, string) (reviewdigest.Snapshot, error) {
		snapshot := digestTestSnapshot()
		snapshot.ProblemCount = 9007199254740991
		snapshot.QuizCount = 9007199254740991
		return snapshot, nil
	})
	response, err := server.GetWaitingReviewCounts(digestTestTLSContext(context.Background(), digestTestIdentity), digestTestRequest())
	if err != nil || response.GetProblemCount() != 9007199254740991 || response.GetQuizCount() != 9007199254740991 {
		t.Fatal("exact native maximum was not preserved")
	}
}

func TestReviewDigestServerExclusiveCutoff(t *testing.T) {
	for _, atCutoff := range []bool{false, true} {
		t.Run(fmt.Sprint("at-cutoff=", atCutoff), func(t *testing.T) {
			var server *ReviewDigestServer
			server = digestTestServer(t, func(context.Context, string, reviewdigest.Instant, string) (reviewdigest.Snapshot, error) {
				finish := digestTestSnapshot().ExpiresAt.Time()
				if !atCutoff {
					finish = finish.Add(-time.Nanosecond)
				}
				server.clock = digestTestClock{finish}
				return digestTestSnapshot(), nil
			})
			_, err := server.GetWaitingReviewCounts(digestTestTLSContext(context.Background(), digestTestIdentity), digestTestRequest())
			want := codes.OK
			if atCutoff {
				want = codes.FailedPrecondition
			}
			requireDigestCode(t, err, want)
		})
	}
}

func TestReviewDigestServerAdmission(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	server := digestTestServer(t, func(context.Context, string, reviewdigest.Instant, string) (reviewdigest.Snapshot, error) {
		close(entered)
		<-release
		return reviewdigest.Snapshot{}, reviewdigest.ErrUnavailable
	})
	done := make(chan error, 1)
	go func() {
		_, err := server.GetWaitingReviewCounts(digestTestTLSContext(context.Background(), digestTestIdentity), digestTestRequest())
		done <- err
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("first call did not enter")
	}
	_, err := server.GetWaitingReviewCounts(digestTestTLSContext(context.Background(), digestTestIdentity), digestTestRequest())
	requireDigestCode(t, err, codes.ResourceExhausted)
	close(release)
	select {
	case err = <-done:
		requireDigestCode(t, err, codes.Unavailable)
	case <-time.After(time.Second):
		t.Fatal("admitted call did not finish")
	}
	if len(server.admission) != 0 {
		t.Fatal("failed operation retained admission permit")
	}
}

func TestReviewDigestServerDeadline(t *testing.T) {
	for _, earlier := range []bool{false, true} {
		t.Run(fmt.Sprint("earlier=", earlier), func(t *testing.T) {
			ctx := context.Background()
			if earlier {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, time.Second)
				defer cancel()
			}
			server := digestTestServer(t, func(call context.Context, _ string, _ reviewdigest.Instant, _ string) (reviewdigest.Snapshot, error) {
				deadline, ok := call.Deadline()
				if !ok || deadline.After(time.Now().Add(2*time.Second)) {
					t.Fatal("two-second maximum was not propagated")
				}
				if earlier {
					parentDeadline, _ := ctx.Deadline()
					if deadline != parentDeadline {
						t.Fatal("earlier caller deadline was extended")
					}
				}
				return digestTestSnapshot(), nil
			})
			_, err := server.GetWaitingReviewCounts(digestTestTLSContext(ctx, digestTestIdentity), digestTestRequest())
			requireDigestCode(t, err, codes.OK)
		})
	}
}

func TestReviewDigestServerCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	server := digestTestServer(t, func(call context.Context, _ string, _ reviewdigest.Instant, _ string) (reviewdigest.Snapshot, error) {
		cancel()
		<-call.Done()
		return digestTestSnapshot(), nil // a late success must be rejected
	})
	_, err := server.GetWaitingReviewCounts(digestTestTLSContext(ctx, digestTestIdentity), digestTestRequest())
	requireDigestCode(t, err, codes.Canceled)
	ctx, cancel = context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	_, err = server.GetWaitingReviewCounts(digestTestTLSContext(ctx, digestTestIdentity), digestTestRequest())
	requireDigestCode(t, err, codes.DeadlineExceeded)
}

func TestReviewDigestServerBudgetExpires(t *testing.T) {
	server := digestTestServer(t, func(call context.Context, _ string, _ reviewdigest.Instant, _ string) (reviewdigest.Snapshot, error) {
		<-call.Done()
		return digestTestSnapshot(), nil
	})
	start := time.Now()
	_, err := server.GetWaitingReviewCounts(digestTestTLSContext(context.Background(), digestTestIdentity), digestTestRequest())
	requireDigestCode(t, err, codes.DeadlineExceeded)
	if elapsed := time.Since(start); elapsed < 2*time.Second || elapsed > 3*time.Second {
		t.Fatalf("call budget elapsed = %v", elapsed)
	}
	if len(server.admission) != 0 {
		t.Fatal("expired call retained admission")
	}
}

func TestReviewDigestServerFinalValidationCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clockCalls, usecaseCalls := 0, 0
	clock := digestClockFunc(func() time.Time {
		clockCalls++
		if clockCalls == 2 {
			// Authentication sampled the first clock value; the application
			// already returned valid evidence before this final clock read.
			cancel()
		}
		return digestTestNow
	})
	server, err := NewReviewDigestServer(digestUseCaseFunc(func(context.Context, string, reviewdigest.Instant, string) (reviewdigest.Snapshot, error) {
		usecaseCalls++
		return digestTestSnapshot(), nil
	}), digestTestIdentity, 1, clock)
	if err != nil {
		t.Fatal(err)
	}
	response, err := server.GetWaitingReviewCounts(digestTestTLSContext(ctx, digestTestIdentity), digestTestRequest())
	requireDigestCode(t, err, codes.Canceled)
	if response != nil || clockCalls != 2 || usecaseCalls != 1 {
		t.Fatal("final cancellation returned evidence or missed its intended boundary")
	}
	if len(server.admission) != 0 {
		t.Fatal("final cancellation retained admission permit")
	}
}

func TestReviewDigestServerFinalValidationDeadline(t *testing.T) {
	var callContext context.Context
	clockCalls, usecaseCalls := 0, 0
	clock := digestClockFunc(func() time.Time {
		clockCalls++
		if clockCalls == 2 {
			if callContext == nil {
				t.Fatal("final clock read preceded the application call")
			}
			// Synchronize with the real child deadline during final validation,
			// rather than depending on a sleep racing against an earlier check.
			<-callContext.Done()
		}
		return digestTestNow
	})
	server, err := NewReviewDigestServer(digestUseCaseFunc(func(ctx context.Context, _ string, _ reviewdigest.Instant, _ string) (reviewdigest.Snapshot, error) {
		usecaseCalls++
		callContext = ctx
		return digestTestSnapshot(), nil
	}), digestTestIdentity, 1, clock)
	if err != nil {
		t.Fatal(err)
	}
	response, err := server.GetWaitingReviewCounts(digestTestTLSContext(context.Background(), digestTestIdentity), digestTestRequest())
	requireDigestCode(t, err, codes.DeadlineExceeded)
	if response != nil || clockCalls != 2 || usecaseCalls != 1 {
		t.Fatal("final deadline returned evidence or missed its intended boundary")
	}
	if len(server.admission) != 0 {
		t.Fatal("final deadline retained admission permit")
	}
}

func TestReviewDigestServerPrivacy(t *testing.T) {
	const private = "private-user@example.invalid SELECT secret FROM content"
	for _, tc := range []struct {
		err  error
		code codes.Code
	}{
		{fmt.Errorf("%s: %w", private, reviewdigest.ErrInvalidArgument), codes.InvalidArgument},
		{fmt.Errorf("%s: %w", private, reviewdigest.ErrFailedPrecondition), codes.FailedPrecondition},
		{fmt.Errorf("%s: %w", private, reviewdigest.ErrOutOfRange), codes.OutOfRange},
		{fmt.Errorf("%s: %w", private, reviewdigest.ErrUnavailable), codes.Unavailable},
		{errors.New(private), codes.Unavailable},
		{status.Error(codes.Internal, private), codes.Unavailable},
	} {
		server := digestTestServer(t, func(context.Context, string, reviewdigest.Instant, string) (reviewdigest.Snapshot, error) {
			return reviewdigest.Snapshot{}, tc.err
		})
		_, err := server.GetWaitingReviewCounts(digestTestTLSContext(context.Background(), digestTestIdentity), digestTestRequest())
		requireDigestCode(t, err, tc.code)
		if strings.Contains(err.Error(), private) || strings.Contains(err.Error(), digestTestIdentity) || strings.Contains(err.Error(), digestTestRequestID) {
			t.Fatal("private diagnostic or identity leaked")
		}
	}
}

func TestReviewDigestServerRejectsInvalidEvidence(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*reviewdigest.Snapshot)
		code codes.Code
	}{
		{"snapshot identity", func(s *reviewdigest.Snapshot) { s.ID = "" }, codes.Unavailable},
		{"out of range", func(s *reviewdigest.Snapshot) { s.QuizCount = 9007199254740992 }, codes.OutOfRange},
		{"pre-window observation", func(s *reviewdigest.Snapshot) {
			s.ObservedAt = reviewdigest.NewInstant(time.Date(2026, 12, 9, 1, 59, 59, 0, time.UTC))
		}, codes.Unavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := digestTestServer(t, func(context.Context, string, reviewdigest.Instant, string) (reviewdigest.Snapshot, error) {
				snapshot := digestTestSnapshot()
				tc.edit(&snapshot)
				return snapshot, nil
			})
			_, err := server.GetWaitingReviewCounts(digestTestTLSContext(context.Background(), digestTestIdentity), digestTestRequest())
			requireDigestCode(t, err, tc.code)
		})
	}
}
