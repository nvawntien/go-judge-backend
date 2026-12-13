package jwt

import (
	"context"
	"github.com/golang-jwt/jwt/v5"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/rbac"
	"strconv"
	"testing"
	"time"
)

func TestCredentialsCarryOptionalCanonicalPremiumExpiry(t *testing.T) {
	cfg := config.JWTConfig{AccessSecret: "synthetic-test-access", RefreshSecret: "synthetic-test-refresh", AccessTTL: time.Minute, RefreshTTL: time.Hour}
	p := NewJWTProvider(cfg)
	expiry := time.Date(2027, 1, 10, 0, 0, 0, 0, time.UTC)
	for _, until := range []time.Time{time.Time{}, expiry} {
		access, _, err := p.GenerateAccessToken(context.Background(), "fixture", "fixture", rbac.RoleUser, until)
		if err != nil {
			t.Fatal(err)
		}
		refresh, _, err := p.GenerateRefreshToken(context.Background(), "fixture", "fixture", rbac.RoleUser, until)
		if err != nil {
			t.Fatal(err)
		}
		for _, token := range []struct{ value, secret string }{{access, cfg.AccessSecret}, {refresh, cfg.RefreshSecret}} {
			parsed, err := jwt.Parse(token.value, func(*jwt.Token) (any, error) { return []byte(token.secret), nil }, jwt.WithValidMethods([]string{"HS256"}))
			if err != nil {
				t.Fatal("credential signature invalid")
			}
			claim, present := parsed.Claims.(jwt.MapClaims)["premium_until"]
			if until.IsZero() {
				if present {
					t.Fatal("free credential must omit entitlement")
				}
			} else if claim != strconv.FormatInt(until.Unix(), 10) {
				t.Fatal("expiry is not the canonical signed string")
			}
		}
	}
}
