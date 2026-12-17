package auth

import (
	"context"
	"errors"
	pkgauth "go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/auth/internal/application/dto"
	"go-judge-system/services/auth/internal/application/port/inbound"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain"
)

type refreshTokenUseCase struct {
	jwt            outbound.JWTProvider
	userRepo       outbound.UserRepository
	logoutAllStore pkgauth.LogoutAllIATStore
	abuse          authAbuse
}

func NewRefreshTokenUseCaseWithAbuse(jwt outbound.JWTProvider, userRepo outbound.UserRepository, logoutAllStore pkgauth.LogoutAllIATStore, limiter outbound.AuthAbuseLimiter, policy config.AuthAbuseConfig) inbound.RefreshTokenUseCase {
	return &refreshTokenUseCase{jwt: jwt, userRepo: userRepo, logoutAllStore: logoutAllStore, abuse: authAbuse{limiter: limiter, policy: policy}}
}

func NewRefreshTokenUseCase(jwt outbound.JWTProvider, userRepo outbound.UserRepository, logoutAllStore pkgauth.LogoutAllIATStore) inbound.RefreshTokenUseCase {
	return &refreshTokenUseCase{
		jwt:            jwt,
		userRepo:       userRepo,
		logoutAllStore: logoutAllStore,
	}
}

func (uc *refreshTokenUseCase) Execute(ctx context.Context, refreshToken string) (*dto.LoginResponse, error) {
	if uc.abuse.limiter != nil {
		if _, err := uc.abuse.allow(ctx, "refresh-token", refreshToken, uc.abuse.policy.RefreshIPLimit, uc.abuse.policy.RefreshWindow); err != nil {
			return &dto.LoginResponse{}, err
		}
	}
	id, username, role, refreshTokenIAT, err := uc.jwt.VerifyRefreshToken(ctx, refreshToken)
	if err != nil || !role.AtLeast(rbac.RoleUser) {
		return &dto.LoginResponse{}, domain.ErrInvalidOrExpiredToken
	}

	logoutAllIAT, err := uc.logoutAllStore.GetLogoutAllIAT(ctx, id)
	if err != nil {
		return &dto.LoginResponse{}, domain.ErrInternalServer.Wrap(err)
	}

	if logoutAllIAT > 0 && refreshTokenIAT <= logoutAllIAT {
		return &dto.LoginResponse{}, domain.ErrInvalidOrExpiredToken
	}

	user, err := uc.userRepo.GetUserById(ctx, id)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return &dto.LoginResponse{}, domain.ErrInvalidOrExpiredToken
		}
		return &dto.LoginResponse{}, domain.ErrInternalServer.Wrap(err)
	}
	if !user.IsActive {
		return &dto.LoginResponse{}, domain.ErrUserInactive
	}
	if user.IsSuspended {
		return &dto.LoginResponse{}, domain.ErrUserSuspended
	}

	credentials, err := IssueCredentials(ctx, uc.jwt, id, username, role, user.PremiumExpiry(), refreshTokenIAT)
	if err != nil {
		return nil, err
	}
	// A refresh that waited must not mint a new session after logout-all. Keep
	// its original iat and check again after signing both credentials.
	cutoff, err := uc.logoutAllStore.GetLogoutAllIAT(ctx, id)
	if err != nil {
		return nil, domain.ErrInternalServer
	}
	if cutoff > 0 && refreshTokenIAT <= cutoff {
		return nil, domain.ErrInvalidOrExpiredToken
	}
	return credentials, nil

}
