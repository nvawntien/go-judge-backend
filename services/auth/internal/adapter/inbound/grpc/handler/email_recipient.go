package handler

import (
	"context"
	"crypto/tls"
	"errors"
	"net/url"
	"time"

	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/auth/internal/application/usecase/recipient"
	d "go-judge-system/services/auth/internal/domain/emailrecipient"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// EmailRecipientHandler is dormant until a separately reviewed private mTLS
// listener registers it. It must never be registered on the public Auth server.
type EmailRecipientHandler struct {
	authv1.UnimplementedNotificationRecipientServiceServer
	useCase  *recipient.GetEmailRecipient
	identity string
}

var _ authv1.NotificationRecipientServiceServer = (*EmailRecipientHandler)(nil)

func NewEmailRecipientHandler(usecase *recipient.GetEmailRecipient, notificationIdentity string) (*EmailRecipientHandler, error) {
	u, err := url.Parse(notificationIdentity)
	if usecase == nil || err != nil || u.Scheme != "spiffe" || u.Host == "" || u.Path == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Port() != "" || len(notificationIdentity) > 256 {
		return nil, d.ErrInvalid
	}
	return &EmailRecipientHandler{useCase: usecase, identity: notificationIdentity}, nil
}

func (h *EmailRecipientHandler) GetEmailRecipient(ctx context.Context, req *authv1.GetEmailRecipientRequest) (*authv1.GetEmailRecipientResponse, error) {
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
	result, err := h.useCase.Execute(ctx, req.GetUserId())
	// Even a dependency returning success after cancellation cannot release a mailbox.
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
		case errors.Is(err, d.ErrInvalid):
			code = codes.InvalidArgument
		case errors.Is(err, d.ErrCapacity):
			code = codes.ResourceExhausted
		}
		return nil, status.Error(code, "recipient request not completed")
	}
	if result.Eligible() {
		return &authv1.GetEmailRecipientResponse{Result: &authv1.GetEmailRecipientResponse_Eligible{Eligible: &authv1.EligibleEmailRecipient{Address: result.Address()}}}, nil
	}
	return &authv1.GetEmailRecipientResponse{Result: &authv1.GetEmailRecipientResponse_Ineligible{Ineligible: &authv1.RecipientIneligible{}}}, nil
}
