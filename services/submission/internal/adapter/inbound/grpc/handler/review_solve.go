package handler

import (
	"context"
	"crypto/tls"
	"errors"
	"net/url"
	"time"

	submissionv1 "go-judge-system/pkg/pb/submission/v1"
	"go-judge-system/services/submission/internal/application/usecase/revieweligibility"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const reviewSolveTimeout = 2 * time.Second

// ReviewSolveHandler exposes the owning solve observation on the private listener.
type ReviewSolveHandler struct {
	submissionv1.UnimplementedReviewSolveServiceServer
	service  *revieweligibility.Service
	identity string
}

func NewReviewSolveHandler(service *revieweligibility.Service, problemIdentity string) (*ReviewSolveHandler, error) {
	identity, err := url.Parse(problemIdentity)
	if service == nil || err != nil || len(problemIdentity) > 256 ||
		identity.Scheme != "spiffe" || identity.Hostname() == "" || identity.Path == "" ||
		identity.User != nil || identity.Host != identity.Hostname() || identity.ForceQuery ||
		identity.RawQuery != "" || identity.Fragment != "" || identity.String() != problemIdentity {
		return nil, errors.New("private solve observation requires a service and Problem workload URI")
	}
	return &ReviewSolveHandler{service: service, identity: problemIdentity}, nil
}

func (h *ReviewSolveHandler) ObserveSolves(ctx context.Context, req *submissionv1.ReviewSolveRequest) (*submissionv1.ReviewSolveResponse, error) {
	if err := h.authorize(ctx); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, reviewSolveTimeout)
	defer cancel()

	request := revieweligibility.Request{
		RequestID:  req.GetRequestId(),
		AuthorID:   req.GetAuthorId(),
		ReviewID:   req.GetReviewId(),
		RevisionID: req.GetRevisionId(),
		Purpose:    req.GetPurpose(),
	}
	observation, err := h.service.Execute(ctx, request)
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		code := codes.Unavailable
		switch {
		case errors.Is(err, context.Canceled):
			code = codes.Canceled
		case errors.Is(err, context.DeadlineExceeded):
			code = codes.DeadlineExceeded
		case errors.Is(err, revieweligibility.ErrInvalid):
			code = codes.InvalidArgument
		}
		return nil, status.Error(code, "solve observation not completed")
	}
	observedAt := timestamppb.New(observation.ObservedAt)
	if observedAt.CheckValid() != nil {
		return nil, status.Error(codes.Unavailable, "solve observation not completed")
	}
	return &submissionv1.ReviewSolveResponse{
		OriginalRequest: &submissionv1.ReviewSolveRequest{
			RequestId:  observation.Request.RequestID,
			AuthorId:   observation.Request.AuthorID,
			ReviewId:   observation.Request.ReviewID,
			RevisionId: observation.Request.RevisionID,
			Purpose:    observation.Request.Purpose,
		},
		DistinctAccepted: observation.DistinctAccepted,
		ObservedAt:       observedAt,
	}, nil
}

func (h *ReviewSolveHandler) authorize(ctx context.Context) error {
	unauthenticated := status.Error(codes.Unauthenticated, "verified workload identity required")
	remote, ok := peer.FromContext(ctx)
	if !ok || remote == nil {
		return unauthenticated
	}
	info, ok := remote.AuthInfo.(credentials.TLSInfo)
	if !ok || !info.State.HandshakeComplete || info.State.Version < tls.VersionTLS12 ||
		len(info.State.PeerCertificates) == 0 || len(info.State.VerifiedChains) == 0 {
		return unauthenticated
	}
	leaf := info.State.PeerCertificates[0]
	chain := info.State.VerifiedChains[0]
	if leaf == nil || len(leaf.Raw) == 0 || len(chain) == 0 || chain[0] == nil || !leaf.Equal(chain[0]) {
		return unauthenticated
	}
	for _, uri := range chain[0].URIs {
		if uri != nil && uri.String() == h.identity {
			return nil
		}
	}
	return status.Error(codes.PermissionDenied, "private method denied")
}
