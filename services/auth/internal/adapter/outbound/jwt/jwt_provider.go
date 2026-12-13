package jwt

import (
	"context"
	"fmt"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type jwtProvider struct {
	accessSecret    string
	refreshSecret   string
	accessTokenTTL  time.Duration
	refreshTokenTTL time.Duration
}

func NewJWTProvider(cfg config.JWTConfig) outbound.JWTProvider {
	return &jwtProvider{
		accessSecret:    cfg.AccessSecret,
		refreshSecret:   cfg.RefreshSecret,
		accessTokenTTL:  cfg.AccessTTL,
		refreshTokenTTL: cfg.RefreshTTL,
	}
}

type customClaims struct {
	PremiumUntil string    `json:"premium_until,omitempty"`
	Role         rbac.Role `json:"role"`
	Username     string    `json:"username"`
	jwt.RegisteredClaims
}

func (p *jwtProvider) GenerateAccessToken(ctx context.Context, userID, username string, role rbac.Role, premiumUntil time.Time, sessionIssuedAt ...int64) (string, int, error) {
	now := time.Now()
	iat, err := issuedAt(now, sessionIssuedAt)
	if err != nil {
		return "", 0, err
	}
	claims := customClaims{
		PremiumUntil: premiumClaim(premiumUntil),
		Role:         role,
		Username:     username,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "auth-service",
			Subject:   userID,
			ExpiresAt: jwt.NewNumericDate(now.Add(p.accessTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(iat),
		},
	}

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(p.accessSecret))
	if err != nil {
		return "", 0, err
	}

	return token, int(p.accessTokenTTL.Seconds()), nil
}

func (p *jwtProvider) GenerateRefreshToken(ctx context.Context, userID, username string, role rbac.Role, premiumUntil time.Time, sessionIssuedAt ...int64) (string, int, error) {
	now := time.Now()
	iat, err := issuedAt(now, sessionIssuedAt)
	if err != nil {
		return "", 0, err
	}
	claims := customClaims{
		PremiumUntil: premiumClaim(premiumUntil),
		Role:         role,
		Username:     username,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "auth-service",
			Subject:   userID,
			ExpiresAt: jwt.NewNumericDate(now.Add(p.refreshTokenTTL)),
			IssuedAt:  jwt.NewNumericDate(iat),
		},
	}

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(p.refreshSecret))
	if err != nil {
		return "", 0, err
	}

	return token, int(p.refreshTokenTTL.Seconds()), nil
}

func premiumClaim(expiry time.Time) string {
	if expiry.IsZero() || expiry.Unix() <= 0 {
		return ""
	}
	return strconv.FormatInt(expiry.Unix(), 10)
}

func issuedAt(now time.Time, origin []int64) (time.Time, error) {
	if len(origin) == 0 {
		return now, nil
	}
	if len(origin) != 1 || origin[0] <= 0 || origin[0] > now.Unix() {
		return time.Time{}, fmt.Errorf("invalid session issuance time")
	}
	return time.Unix(origin[0], 0), nil
}

func (p *jwtProvider) VerifyAccessToken(ctx context.Context, tokenStr string) (string, string, rbac.Role, error) {
	userID, username, role, _, err := p.verifyToken(ctx, tokenStr, p.accessSecret)
	return userID, username, role, err
}

func (p *jwtProvider) VerifyRefreshToken(ctx context.Context, tokenStr string) (string, string, rbac.Role, int64, error) {
	return p.verifyToken(ctx, tokenStr, p.refreshSecret)
}

func (p *jwtProvider) verifyToken(ctx context.Context, tokenStr string, secret string) (string, string, rbac.Role, int64, error) {
	claims := &customClaims{}
	token, err := jwt.ParseWithClaims(tokenStr, claims, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(secret), nil
	})

	if err != nil || !token.Valid {
		return "", "", "", 0, fmt.Errorf("token invalid or expired")
	}

	if claims.IssuedAt == nil {
		return "", "", "", 0, fmt.Errorf("token missing issued-at")
	}

	return claims.Subject, claims.Username, claims.Role, claims.IssuedAt.Unix(), nil
}
