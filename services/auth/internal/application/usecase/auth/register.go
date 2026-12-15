package auth

import (
	"context"
	"errors"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/response"
	"time"

	"go-judge-system/services/auth/internal/application/dto"
	"go-judge-system/services/auth/internal/application/port/inbound"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain"
	"go-judge-system/services/auth/internal/domain/entity"
	"go-judge-system/services/auth/internal/domain/valueobject"
)

const verificationTokenTTL = 24 * 7 * time.Hour

type register struct {
	userRepo        outbound.RegistrationRepository
	mailProvider    outbound.MailProvider
	tokenGenerator  outbound.TokenGenerator
	tokenRepo       outbound.TokenRepository
	passwordEncoder outbound.PasswordEncoder
	abuse           authAbuse
}

func NewRegisterUseCaseWithAbuse(userRepo outbound.RegistrationRepository, mailProvider outbound.MailProvider, tokenGenerator outbound.TokenGenerator, tokenRepo outbound.TokenRepository, passwordEncoder outbound.PasswordEncoder, admission outbound.AbuseAdmission, policy config.AuthAbuseConfig) inbound.RegisterUseCase {
	return &register{userRepo: userRepo, mailProvider: mailProvider, tokenGenerator: tokenGenerator, tokenRepo: tokenRepo, passwordEncoder: passwordEncoder, abuse: authAbuse{admission: admission, policy: policy}}
}

func NewRegisterUseCase(
	userRepo outbound.RegistrationRepository,
	mailProvider outbound.MailProvider,
	tokenGenerator outbound.TokenGenerator,
	tokenRepo outbound.TokenRepository,
	passwordEncoder outbound.PasswordEncoder,
) inbound.RegisterUseCase {
	return &register{
		userRepo:        userRepo,
		mailProvider:    mailProvider,
		tokenGenerator:  tokenGenerator,
		tokenRepo:       tokenRepo,
		passwordEncoder: passwordEncoder,
	}
}

func (r *register) Execute(ctx context.Context, req dto.RegisterRequest) error {
	emailVO, err := valueobject.NewEmail(req.Email)
	if err != nil {
		return domain.ErrInvalidEmail
	}
	if r.abuse.admission != nil {
		clientIP, err := r.abuse.clientIP(ctx)
		if err != nil {
			return err
		}
		result, err := r.abuse.acquire(ctx, outbound.AdmissionRequest{Scopes: []outbound.AdmissionScope{
			{Purpose: "register:ip-email", Scope: ipTargetScope(clientIP, emailVO.String()), Limit: r.abuse.policy.RegisterIPEmailLimit, Window: r.abuse.policy.MailHourlyWindow},
			{Purpose: "register:ip-hour", Scope: clientIP, Limit: r.abuse.policy.RegisterBroadIPHourlyLimit, Window: r.abuse.policy.MailHourlyWindow},
			{Purpose: "register:ip-day", Scope: clientIP, Limit: r.abuse.policy.RegisterBroadIPDailyLimit, Window: r.abuse.policy.MailDailyWindow},
		}})
		if err != nil {
			return err
		}
		if !result.Allowed {
			return response.NewRateLimitError("too many requests, please try again later", result.RetryAfter)
		}
	}

	if err := valueobject.ValidatePlainPassword(req.Password); err != nil {
		return domain.ErrPasswordTooWeak
	}

	_, err = r.userRepo.GetUserByEmail(ctx, emailVO.String())
	if err != nil && !errors.Is(err, domain.ErrUserNotFound) {
		return domain.ErrInternalServer.Wrap(err)
	}
	if err == nil {
		return domain.ErrEmailAlreadyExists
	}

	_, err = r.userRepo.GetUserByUsername(ctx, req.Username)
	if err != nil && !errors.Is(err, domain.ErrUserNotFound) {
		return domain.ErrInternalServer.Wrap(err)
	}
	if err == nil {
		return domain.ErrUsernameAlreadyExists
	}

	hashedPwd, err := r.passwordEncoder.HashAndSalt([]byte(req.Password))
	if err != nil {
		return domain.ErrInternalServer.Wrap(err)
	}

	passwordVO := valueobject.NewPasswordFromHash(hashedPwd)

	user := entity.NewUser(req.FullName, req.Username, emailVO, passwordVO)

	rawToken := r.tokenGenerator.Generate(user.ID)
	hashedToken := r.tokenGenerator.Hash(rawToken)

	if err := r.tokenRepo.Save(ctx, outbound.TokenPurposeVerifyEmail, hashedToken, user.ID, verificationTokenTTL); err != nil {
		return domain.ErrInternalServer.Wrap(err)
	}
	if err := r.userRepo.CreateUser(ctx, user); err != nil {
		// The raw token has never left this request. The cache TTL bounds
		// cleanup even if the request is canceled during account creation.
		_ = r.tokenRepo.Delete(ctx, outbound.TokenPurposeVerifyEmail, hashedToken)
		if errors.Is(err, domain.ErrDuplicateEntry) {
			return domain.ErrUserAlreadyActive
		}
		return domain.ErrInternalServer.Wrap(err)
	}

	// Send verification email — failure is non-critical, user can resend
	_ = r.mailProvider.SendVerificationEmail(ctx, user.Email, rawToken)

	return nil
}
