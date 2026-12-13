package handler

import (
	"context"
	"crypto/tls"
	"errors"
	"net/url"

	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/auth/internal/application/port/inbound"
	d "go-judge-system/services/auth/internal/domain/directory"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// ModeratorDirectoryHandler is deliberately NOT registered on the public Auth
// server. A separately reviewed private mTLS listener must own registration.
type ModeratorDirectoryHandler struct {
	authv1.UnimplementedModeratorDirectoryServiceServer
	useCase  inbound.ListDigestRecipientsUseCase
	identity string
}

var _ authv1.ModeratorDirectoryServiceServer = (*ModeratorDirectoryHandler)(nil)

func NewModeratorDirectoryHandler(useCase inbound.ListDigestRecipientsUseCase, identity string) (*ModeratorDirectoryHandler, error) {
	u, err := url.Parse(identity)
	if useCase == nil || err != nil || u.Scheme != "spiffe" || u.Host == "" || u.Path == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Port() != "" || len(identity) > 256 {
		return nil, d.ErrInvalid
	}
	return &ModeratorDirectoryHandler{useCase: useCase, identity: identity}, nil
}

func (h *ModeratorDirectoryHandler) ListDigestRecipients(ctx context.Context, req *authv1.ListDigestRecipientsRequest) (*authv1.ListDigestRecipientsResponse, error) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "verified private identity required")
	}
	t, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || !t.State.HandshakeComplete || t.State.Version < tls.VersionTLS12 || len(t.State.VerifiedChains) == 0 || len(t.State.VerifiedChains[0]) == 0 {
		return nil, status.Error(codes.Unauthenticated, "verified private identity required")
	}
	allowed := false
	for _, uri := range t.State.VerifiedChains[0][0].URIs {
		if uri.String() == h.identity {
			allowed = true
		}
	}
	if !allowed {
		return nil, status.Error(codes.PermissionDenied, "private method denied")
	}
	if req == nil || req.DueAt == nil || req.DueAt.CheckValid() != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid directory request")
	}
	page, err := h.useCase.Execute(ctx, h.identity, d.Request{RequestID: req.RequestId, DueAt: req.DueAt.AsTime(), SnapshotID: req.SnapshotId, PageToken: req.PageToken, PageSize: req.PageSize})
	if err != nil {
		code := codes.Unavailable
		switch {
		case errors.Is(err, context.Canceled):
			code = codes.Canceled
		case errors.Is(err, context.DeadlineExceeded):
			code = codes.DeadlineExceeded
		case errors.Is(err, d.ErrInvalid):
			code = codes.InvalidArgument
		case errors.Is(err, d.ErrBinding):
			code = codes.FailedPrecondition
		case errors.Is(err, d.ErrCapacity):
			code = codes.ResourceExhausted
		}
		return nil, status.Error(code, "directory request not completed")
	}
	return &authv1.ListDigestRecipientsResponse{SnapshotId: page.SnapshotID.String(), ObservedAt: timestamppb.New(page.ObservedAt), ExpiresAt: timestamppb.New(page.ExpiresAt), UserIds: page.UserIDs, NextPageToken: page.NextPageToken}, nil
}
