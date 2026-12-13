package auth

import (
	"context"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/auth/internal/application/dto"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain"
	"time"
)

// IssueCredentials uses only the authoritative entitlement supplied by the
// loaded account. Callers retain their existing username and role semantics.
func IssueCredentials(ctx context.Context, provider outbound.JWTProvider, id, username string, role rbac.Role, expiry time.Time, sessionIssuedAt ...int64) (*dto.LoginResponse, error) {
	access, accessTTL, err := provider.GenerateAccessToken(ctx, id, username, role, expiry, sessionIssuedAt...)
	if err != nil {
		return nil, domain.ErrInternalServer
	}
	refresh, refreshTTL, err := provider.GenerateRefreshToken(ctx, id, username, role, expiry, sessionIssuedAt...)
	if err != nil {
		return nil, domain.ErrInternalServer
	}
	return &dto.LoginResponse{AccessToken: access, AccessExpire: accessTTL, RefreshToken: refresh, RefreshExpire: refreshTTL}, nil
}
