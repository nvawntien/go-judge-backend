package grpc

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/url"
	"time"

	problemv1 "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/services/problem/internal/domain/reviewdigest"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	reviewDigestCallBudget   = 2 * time.Second
	maxReviewDigestAdmission = 64
)

// ReviewDigestUseCase is the operation-specific application boundary. The caller
// argument comes only from the verified workload certificate, never metadata.
type ReviewDigestUseCase interface {
	Execute(context.Context, string, reviewdigest.Instant, string) (reviewdigest.Snapshot, error)
}

// ReviewDigestServer is dormant: constructing it neither registers a service nor
// opens a listener. Activation requires an independently established private
// mTLS listener, trust policy, capacity and exact workload identity assignment.
// It deliberately has no logger: raw errors, identities, metadata and content
// cannot accidentally become digest telemetry through this adapter.
type ReviewDigestServer struct {
	problemv1.UnimplementedReviewDigestServiceServer
	usecase     ReviewDigestUseCase
	workloadURI string
	admission   chan struct{}
	clock       reviewdigest.Clock
}

var _ problemv1.ReviewDigestServiceServer = (*ReviewDigestServer)(nil)

// NewReviewDigestServer accepts trusted composition inputs only. The exact URI
// SAN allowlist applies to GetWaitingReviewCounts alone; it is not a role or a
// generic service-wide authorization grant. No runtime listener uses it yet.
func NewReviewDigestServer(usecase ReviewDigestUseCase, workloadURI string, admission int, clock reviewdigest.Clock) (*ReviewDigestServer, error) {
	identity, err := url.Parse(workloadURI)
	if err != nil || identity == nil || !identity.IsAbs() || identity.Host == "" || identity.User != nil || identity.RawQuery != "" || identity.Fragment != "" || identity.String() != workloadURI || usecase == nil || clock == nil || admission <= 0 || admission > maxReviewDigestAdmission {
		return nil, errors.New("invalid review digest server configuration")
	}
	return &ReviewDigestServer{usecase: usecase, workloadURI: workloadURI, admission: make(chan struct{}, admission), clock: clock}, nil
}

func (s *ReviewDigestServer) GetWaitingReviewCounts(ctx context.Context, req *problemv1.GetWaitingReviewCountsRequest) (*problemv1.GetWaitingReviewCountsResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewDigestCallBudget)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return nil, reviewDigestStatus(err)
	}
	caller, err := s.authenticatedCaller(ctx)
	if err != nil {
		return nil, err
	}
	if req == nil || req.DueAt == nil || req.DueAt.CheckValid() != nil || reviewdigest.ValidateUUID(req.RequestId) != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid review digest request")
	}
	select {
	case s.admission <- struct{}{}:
		defer func() { <-s.admission }()
	default:
		return nil, status.Error(codes.ResourceExhausted, "review digest capacity exhausted")
	}
	if err := ctx.Err(); err != nil {
		return nil, reviewDigestStatus(err)
	}
	due := reviewdigest.Instant{Seconds: req.DueAt.Seconds, Nanos: req.DueAt.Nanos}
	snapshot, err := s.usecase.Execute(ctx, req.RequestId, due, caller)
	if ctx.Err() != nil {
		return nil, reviewDigestStatus(ctx.Err())
	}
	if err != nil {
		return nil, reviewDigestStatus(err)
	}
	// Validate output again at the wire boundary. Invalid storage/use-case
	// evidence is an unavailable dependency, never a caller input error.
	binding := reviewdigest.Binding{RequestID: req.RequestId, Caller: caller, Purpose: reviewdigest.CountsPurpose, Due: due}
	if err := snapshot.Validate(binding); err != nil {
		if errors.Is(err, reviewdigest.ErrOutOfRange) {
			return nil, reviewDigestStatus(err)
		}
		return nil, status.Error(codes.Unavailable, "review digest unavailable")
	}
	now := s.clock.Now()
	if _, err := reviewdigest.Window(now, due); err != nil {
		return nil, reviewDigestStatus(err)
	}
	if snapshot.ObservedAt.Compare(reviewdigest.NewInstant(now)) > 0 {
		return nil, status.Error(codes.Unavailable, "review digest unavailable")
	}
	response := &problemv1.GetWaitingReviewCountsResponse{
		SnapshotId:   snapshot.ID,
		ObservedAt:   &timestamppb.Timestamp{Seconds: snapshot.ObservedAt.Seconds, Nanos: snapshot.ObservedAt.Nanos},
		ExpiresAt:    &timestamppb.Timestamp{Seconds: snapshot.ExpiresAt.Seconds, Nanos: snapshot.ExpiresAt.Nanos},
		ProblemCount: snapshot.ProblemCount,
		QuizCount:    snapshot.QuizCount,
	}
	if err := ctx.Err(); err != nil {
		return nil, reviewDigestStatus(err)
	}
	return response, nil
}

func (s *ReviewDigestServer) authenticatedCaller(ctx context.Context) (string, error) {
	remote, ok := peer.FromContext(ctx)
	if !ok {
		return "", status.Error(codes.Unauthenticated, "verified workload identity required")
	}
	info, ok := remote.AuthInfo.(credentials.TLSInfo)
	if !ok || !info.State.HandshakeComplete || info.State.Version < tls.VersionTLS12 || len(info.State.PeerCertificates) == 0 {
		return "", status.Error(codes.Unauthenticated, "verified workload identity required")
	}
	leaf := info.State.PeerCertificates[0]
	if leaf == nil {
		return "", status.Error(codes.Unauthenticated, "verified workload identity required")
	}
	verified := false
	for _, chain := range info.State.VerifiedChains {
		if len(chain) > 0 && chain[0] != nil && len(leaf.Raw) > 0 && bytes.Equal(chain[0].Raw, leaf.Raw) {
			verified = true
			break
		}
	}
	now := s.clock.Now()
	if !verified || now.Before(leaf.NotBefore) || now.After(leaf.NotAfter) || !reviewDigestClientUsage(leaf) {
		return "", status.Error(codes.Unauthenticated, "verified workload identity required")
	}
	for _, identity := range leaf.URIs {
		if identity != nil && identity.String() == s.workloadURI {
			return s.workloadURI, nil
		}
	}
	return "", status.Error(codes.PermissionDenied, "workload is not authorized for review digest")
}

func reviewDigestClientUsage(cert *x509.Certificate) bool {
	for _, usage := range cert.ExtKeyUsage {
		if usage == x509.ExtKeyUsageClientAuth || usage == x509.ExtKeyUsageAny {
			return true
		}
	}
	return false
}

func reviewDigestStatus(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return status.Error(codes.Canceled, "review digest canceled")
	case errors.Is(err, context.DeadlineExceeded):
		return status.Error(codes.DeadlineExceeded, "review digest deadline exceeded")
	case errors.Is(err, reviewdigest.ErrInvalidArgument):
		return status.Error(codes.InvalidArgument, "invalid review digest request")
	case errors.Is(err, reviewdigest.ErrFailedPrecondition):
		return status.Error(codes.FailedPrecondition, "review digest request cannot be used")
	case errors.Is(err, reviewdigest.ErrOutOfRange):
		return status.Error(codes.OutOfRange, "review digest count out of range")
	default:
		return status.Error(codes.Unavailable, "review digest unavailable")
	}
}
