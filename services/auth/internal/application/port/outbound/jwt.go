package outbound

import (
	"context"
	"go-judge-system/pkg/rbac"
	"time"
)

type JWTProvider interface {
	GenerateAccessToken(ctx context.Context, userID, username string, role rbac.Role, premiumUntil time.Time, sessionIssuedAt ...int64) (string, int, error)
	GenerateRefreshToken(ctx context.Context, userID, username string, role rbac.Role, premiumUntil time.Time, sessionIssuedAt ...int64) (string, int, error)
	VerifyAccessToken(ctx context.Context, token string) (string, string, rbac.Role, error)
	VerifyRefreshToken(ctx context.Context, token string) (string, string, rbac.Role, int64, error)
}
