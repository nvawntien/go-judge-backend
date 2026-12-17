package auth

import (
	"context"
	"strings"
	"time"

	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type statementAccounts struct {
	client authv1.PublicUserServiceClient
}

// NewCurrentStatementAccount reuses the existing Auth method. The caller must
// supply the approved authenticated client; this adapter creates no plaintext
// connection and no permissive local eligibility provider.
func NewCurrentStatementAccount(client authv1.PublicUserServiceClient) outbound.CurrentStatementAccount {
	return &statementAccounts{client: client}
}

func (a *statementAccounts) ResolveCurrentAccount(ctx context.Context, username string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if a == nil || a.client == nil || strings.TrimSpace(username) == "" {
		return "", reservation.ErrStatementUnavailable
	}
	user, err := a.client.ResolvePublicUser(ctx, &authv1.ResolvePublicUserRequest{Username: username})
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		if status.Code(err) == codes.NotFound || status.Code(err) == codes.InvalidArgument {
			return "", domain.ErrPermissionDenied
		}
		return "", reservation.ErrStatementUnavailable
	}
	if user == nil || !reservation.ValidUUID(user.GetUserId()) || strings.TrimSpace(user.GetUsername()) == "" {
		return "", reservation.ErrStatementUnavailable
	}
	return user.GetUserId(), nil
}
