package auth

import (
	"context"
	"errors"
	"github.com/golang-jwt/jwt/v5"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/rbac"
	jwtadapter "go-judge-system/services/auth/internal/adapter/outbound/jwt"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain"
	"strconv"
	"testing"
	"time"
)

func TestRefreshUsesCurrentMembershipAndPreservesTokenRole(t *testing.T) {
	cfg := config.JWTConfig{AccessSecret: "synthetic-refresh-access", RefreshSecret: "synthetic-refresh-refresh", AccessTTL: time.Minute, RefreshTTL: time.Hour}
	provider := jwtadapter.NewJWTProvider(cfg)
	user := testSessionUser()
	expiry := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	// Presented refresh credential has no premium and retains its original role.
	origin := time.Now().Add(-time.Minute).Unix()
	token, _, err := provider.GenerateRefreshToken(context.Background(), user.ID, user.Username, rbac.RoleModerator, time.Time{}, origin)
	if err != nil {
		t.Fatal(err)
	}
	uc := NewRefreshTokenUseCase(provider, &sessionUserRepository{user: user}, &sessionIATStore{})
	for _, until := range []*time.Time{&expiry, nil} {
		user.PremiumUntil = until
		res, err := uc.Execute(context.Background(), token)
		if err != nil {
			t.Fatal(err)
		}
		for _, value := range []struct{ token, secret string }{{res.AccessToken, cfg.AccessSecret}, {res.RefreshToken, cfg.RefreshSecret}} {
			parsed, err := jwt.Parse(value.token, func(*jwt.Token) (any, error) { return []byte(value.secret), nil }, jwt.WithValidMethods([]string{"HS256"}))
			if err != nil {
				t.Fatal("invalid renewed credential")
			}
			claims := parsed.Claims.(jwt.MapClaims)
			if claims["iat"] != float64(origin) {
				t.Fatal("refresh escaped the originating session epoch")
			}
			if claims["role"] != string(rbac.RoleModerator) {
				t.Fatal("refresh changed existing role semantics")
			}
			if until == nil {
				if _, present := claims["premium_until"]; present {
					t.Fatal("revoked premium survived refresh")
				}
			} else if claims["premium_until"] != strconv.FormatInt(expiry.Unix(), 10) {
				t.Fatal("refresh trusted stale entitlement")
			}
		}
		// Reuse an old premium-bearing refresh to prove revoke reads current state.
		token = res.RefreshToken
	}
}

type revokingRefreshSigner struct {
	outbound.JWTProvider
	store *sessionIATStore
}

func (j revokingRefreshSigner) GenerateRefreshToken(ctx context.Context, id, username string, role rbac.Role, expiry time.Time, iat ...int64) (string, int, error) {
	token, ttl, err := j.JWTProvider.GenerateRefreshToken(ctx, id, username, role, expiry, iat...)
	j.store.value = time.Now().Unix()
	return token, ttl, err
}

func TestRefreshCannotEscapeLogoutAllDuringIssuance(t *testing.T) {
	cfg := config.JWTConfig{AccessSecret: "synthetic-race-access", RefreshSecret: "synthetic-race-refresh", AccessTTL: time.Minute, RefreshTTL: time.Hour}
	provider := jwtadapter.NewJWTProvider(cfg)
	user := testSessionUser()
	token, _, err := provider.GenerateRefreshToken(context.Background(), user.ID, user.Username, user.Role, time.Time{}, time.Now().Add(-time.Minute).Unix())
	if err != nil {
		t.Fatal(err)
	}
	store := &sessionIATStore{}
	uc := NewRefreshTokenUseCase(revokingRefreshSigner{JWTProvider: provider, store: store}, &sessionUserRepository{user: user}, store)
	res, err := uc.Execute(context.Background(), token)
	if !errors.Is(err, domain.ErrInvalidOrExpiredToken) || res != nil {
		t.Fatal("in-flight refresh returned a session after logout-all")
	}
}
