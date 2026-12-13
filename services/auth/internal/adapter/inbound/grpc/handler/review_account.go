package handler

import (
	"context"
	"crypto/tls"
	"errors"
	"net/url"
	"time"

	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/auth/internal/application/usecase/user"
	d "go-judge-system/services/auth/internal/domain/accountstate"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ReviewAccountHandler is dormant until a separately reviewed private mTLS
// listener registers it. It must never be registered on the public Auth server.
type ReviewAccountHandler struct {
	authv1.UnimplementedReviewAccountServiceServer
	useCase  *user.ReviewAccountObservation
	identity string
}

var _ authv1.ReviewAccountServiceServer = (*ReviewAccountHandler)(nil)

func NewReviewAccountHandler(usecase *user.ReviewAccountObservation, problemIdentity string) (*ReviewAccountHandler, error) {
	u, err := url.Parse(problemIdentity)
	if usecase == nil || err != nil || u.Scheme != "spiffe" || u.Host == "" || u.Path == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Port() != "" || len(problemIdentity) > 256 {
		return nil, d.ErrInvalidIdentity
	}
	return &ReviewAccountHandler{useCase: usecase, identity: problemIdentity}, nil
}

func (h *ReviewAccountHandler) ObserveAccount(ctx context.Context, req *authv1.ReviewAccountRequest) (*authv1.ReviewAccountResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	p, ok := peer.FromContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "verified private identity required")
	}
	t, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || !t.State.HandshakeComplete || t.State.Version < tls.VersionTLS12 || len(t.State.VerifiedChains) == 0 || len(t.State.VerifiedChains[0]) == 0 || t.State.VerifiedChains[0][0] == nil {
		return nil, status.Error(codes.Unauthenticated, "verified private identity required")
	}
	allowed := false
	for _, uri := range t.State.VerifiedChains[0][0].URIs {
		if uri != nil && uri.String() == h.identity {
			allowed = true
		}
	}
	if !allowed {
		return nil, status.Error(codes.PermissionDenied, "private method denied")
	}
	request := d.ReviewRequest{RequestID: req.GetRequestId(), AuthorID: req.GetAuthorId(), ReviewID: req.GetReviewId(), RevisionID: req.GetRevisionId(), Purpose: req.GetPurpose()}
	result, err := h.useCase.ObserveAccount(ctx, request)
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
		case errors.Is(err, d.ErrInvalidIdentity):
			code = codes.InvalidArgument
		}
		return nil, status.Error(code, "account observation not completed")
	}
	observed := timestamppb.New(result.ObservedAt)
	if result.Request != request || result.Request.Validate() != nil || result.ObservedAt.IsZero() || observed.CheckValid() != nil {
		return nil, status.Error(codes.Unavailable, "account observation not completed")
	}
	return &authv1.ReviewAccountResponse{OriginalRequest: &authv1.ReviewAccountRequest{RequestId: result.Request.RequestID, AuthorId: result.Request.AuthorID, ReviewId: result.Request.ReviewID, RevisionId: result.Request.RevisionID, Purpose: result.Request.Purpose}, Eligible: result.Eligible, ObservedAt: observed}, nil
}
