package auth

import (
	"context"
	"errors"
	pkgauth "go-judge-system/pkg/auth"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/auth/internal/application/dto"
	"go-judge-system/services/auth/internal/application/port/inbound"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain"
	"go-judge-system/services/auth/internal/domain/entity"
	"math"
	"strings"
)

type loginUseCase struct {
	userRepo        outbound.UserRepository
	passwordEncoder outbound.PasswordEncoder
	jwtProvider     outbound.JWTProvider
	logoutAllStore  pkgauth.LogoutAllIATStore
	abuse           authAbuse
}

func NewLoginUseCase(userRepo outbound.UserRepository, passwordEncoder outbound.PasswordEncoder, jwtProvider outbound.JWTProvider, logoutAllStore pkgauth.LogoutAllIATStore) inbound.LoginUseCase {
	return &loginUseCase{userRepo: userRepo, passwordEncoder: passwordEncoder, jwtProvider: jwtProvider, logoutAllStore: logoutAllStore}
}

func NewLoginUseCaseWithAbuse(userRepo outbound.UserRepository, passwordEncoder outbound.PasswordEncoder, jwtProvider outbound.JWTProvider, logoutAllStore pkgauth.LogoutAllIATStore, limiter outbound.AuthAbuseLimiter, policy config.AuthAbuseConfig) inbound.LoginUseCase {
	return &loginUseCase{userRepo: userRepo, passwordEncoder: passwordEncoder, jwtProvider: jwtProvider, logoutAllStore: logoutAllStore, abuse: authAbuse{limiter: limiter, policy: policy}}
}

func (uc *loginUseCase) Execute(ctx context.Context, req dto.LoginRequest) (*dto.LoginResponse, error) {
	identifier := normalizedIdentifier(req.Identifier)
	var clientIP string
	if uc.abuse.limiter != nil {
		var err error
		clientIP, err = uc.abuse.clientIP(ctx)
		if err != nil {
			return nil, err
		}
		if err := uc.abuse.checkFailureLimit(ctx, "login:ip-identifier", loginIPIdentifierScope(clientIP, identifier), uc.abuse.policy.LoginIPIdentifierLimit); err != nil {
			return nil, err
		}
		if err := uc.abuse.checkFailureLimit(ctx, "login:ip", clientIP, uc.abuse.policy.LoginBroadIPLimit); err != nil {
			return nil, err
		}
		if err := uc.abuse.delayForIdentifierRisk(ctx, identifier); err != nil {
			return nil, err
		}
	}
	user, err := uc.resolveUser(ctx, identifier)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			if err := uc.recordLoginFailure(ctx, clientIP, identifier); err != nil {
				return nil, err
			}
			return nil, domain.ErrInvalidCredentials
		}
		return nil, domain.ErrInternalServer.Wrap(err)
	}

	if !user.IsActive {
		return nil, domain.ErrUserInactive
	}
	if user.IsSuspended {
		return nil, domain.ErrUserSuspended
	}

	if check := uc.passwordEncoder.ComparePasswords(user.Password, []byte(req.Password)); !check {
		if err := uc.recordLoginFailure(ctx, clientIP, identifier); err != nil {
			return nil, err
		}
		return nil, domain.ErrInvalidCredentials
	}
	if uc.abuse.limiter != nil {
		_ = uc.abuse.limiter.Reset(ctx, "login:ip-identifier", loginIPIdentifierScope(clientIP, identifier))
		_ = uc.abuse.limiter.Reset(ctx, "login:identifier", identifier)
	}

	waited, err := waitForTokenIssuedAfterInvalidation(ctx, uc.logoutAllStore, user.ID)
	if err != nil {
		return nil, domain.ErrInternalServer.Wrap(err)
	}
	if waited {
		user, err = uc.userRepo.GetUserById(ctx, user.ID)
		if err != nil {
			return nil, domain.ErrInternalServer.Wrap(err)
		}
		if !user.IsActive {
			return nil, domain.ErrUserInactive
		}
		if user.IsSuspended {
			return nil, domain.ErrUserSuspended
		}
	}

	if !user.Role.AtLeast(rbac.RoleUser) {
		return nil, domain.ErrInvalidCredentials
	}

	return IssueCredentials(ctx, uc.jwtProvider, user.ID, user.Username, user.Role, user.PremiumExpiry())

}

func (uc *loginUseCase) recordLoginFailure(ctx context.Context, clientIP, identifier string) error {
	if uc.abuse.limiter == nil {
		return nil
	}
	pairExceeded, pairRetry, err := uc.abuse.recordFailure(ctx, "login:ip-identifier", loginIPIdentifierScope(clientIP, identifier), uc.abuse.policy.LoginIPIdentifierLimit, uc.abuse.policy.LoginWindow)
	if err != nil {
		return err
	}
	_, _, err = uc.abuse.recordFailure(ctx, "login:identifier", identifier, math.MaxInt, uc.abuse.policy.LoginWindow)
	if err != nil {
		return err
	}
	broadExceeded, broadRetry, err := uc.abuse.recordFailure(ctx, "login:ip", clientIP, uc.abuse.policy.LoginBroadIPLimit, uc.abuse.policy.LoginWindow)
	if err != nil {
		return err
	}
	if pairExceeded {
		return response.NewRateLimitError("too many requests, please try again later", pairRetry)
	}
	if broadExceeded {
		return response.NewRateLimitError("too many requests, please try again later", broadRetry)
	}
	return nil
}

func (uc *loginUseCase) resolveUser(ctx context.Context, identifier string) (*entity.User, error) {
	if strings.Contains(identifier, "@") {
		return uc.userRepo.GetUserByEmail(ctx, identifier)
	}
	return uc.userRepo.GetUserByUsername(ctx, identifier)
}
