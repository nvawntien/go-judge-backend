package membership

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/rbac"
	jwtadapter "go-judge-system/services/auth/internal/adapter/outbound/jwt"
	"go-judge-system/services/auth/internal/application/dto"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain"
	"testing"
	"time"
)

type revokingSigner struct {
	outbound.JWTProvider
	afterMint func()
}

func (j revokingSigner) GenerateRefreshToken(ctx context.Context, id, username string, role rbac.Role, expiry time.Time, iat ...int64) (string, int, error) {
	token, ttl, err := j.JWTProvider.GenerateRefreshToken(ctx, id, username, role, expiry, iat...)
	if j.afterMint != nil {
		j.afterMint()
	}
	return token, ttl, err
}

type racingSessionStore struct{ cutoff int64 }

func (s *racingSessionStore) GetLogoutAllIAT(context.Context, string) (int64, error) {
	s.cutoff = time.Now().Unix()
	return 0, nil
}
func (s *racingSessionStore) SetLogoutAllIAT(_ context.Context, _ string, iat int64) error {
	s.cutoff = iat
	return nil
}

func TestCheckoutCannotEscapeConcurrentLogoutAll(t *testing.T) {
	cfg := config.JWTConfig{AccessSecret: "synthetic-lineage-access", RefreshSecret: "synthetic-lineage-refresh", AccessTTL: 15 * time.Minute, RefreshTTL: time.Hour}
	for _, phase := range []string{"during-issuance", "after-final-read", "store-outage"} {
		t.Run(phase, func(t *testing.T) {
			s, repo, _, claims, _ := membershipFixture()
			claims.TokenIssuedAt = time.Now().Add(-time.Minute).Unix()
			provider := jwtadapter.NewJWTProvider(cfg)
			store := &membershipSessions{}
			s.sessions = store
			s.jwt = provider
			late := &racingSessionStore{}
			switch phase {
			case "during-issuance":
				s.jwt = revokingSigner{JWTProvider: provider, afterMint: func() { store.cutoff = time.Now().Unix() }}
			case "after-final-read":
				s.sessions = late
			case "store-outage":
				store.err = errors.New("synthetic revocation store failure")
			}
			res, err := s.Checkout(context.Background(), claims, dto.CheckoutRequest{RequestID: uuid.NewString(), Confirm: true})
			if phase == "during-issuance" {
				if !errors.Is(err, domain.ErrInvalidOrExpiredToken) || res != nil {
					t.Fatal("revoked checkout returned credentials")
				}
			} else if phase == "store-outage" {
				if !errors.Is(err, domain.ErrInternalServer) || res != nil {
					t.Fatal("revocation outage did not fail closed")
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				_, _, _, iat, err := provider.VerifyRefreshToken(context.Background(), res.Credentials.RefreshToken)
				if err != nil || iat != claims.TokenIssuedAt || iat > late.cutoff {
					t.Fatal("late logout-all cannot invalidate renewed session")
				}
			}
			if len(repo.audits) != 1 {
				t.Fatal("credential race duplicated membership operation")
			}
		})
	}
}

func TestCheckoutRejectsMissingSessionEpochBeforeMutation(t *testing.T) {
	s, repo, _, claims, _ := membershipFixture()
	claims.TokenIssuedAt = 0
	_, err := s.Checkout(context.Background(), claims, dto.CheckoutRequest{RequestID: uuid.NewString(), Confirm: true})
	if !errors.Is(err, domain.ErrInvalidOrExpiredToken) || repo.writes != 0 {
		t.Fatal("missing session origin reached mutation")
	}
}

var _ auth.LogoutAllIATStore = (*racingSessionStore)(nil)
