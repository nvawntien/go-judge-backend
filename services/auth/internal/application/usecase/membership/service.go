package membership

import (
	"context"
	"errors"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/auth/internal/application/dto"
	"go-judge-system/services/auth/internal/application/port/inbound"
	"go-judge-system/services/auth/internal/application/port/outbound"
	authusecase "go-judge-system/services/auth/internal/application/usecase/auth"
	"go-judge-system/services/auth/internal/domain"
	"go-judge-system/services/auth/internal/domain/entity"

	"github.com/google/uuid"
)

type service struct {
	repo     outbound.MembershipRepository
	jwt      outbound.JWTProvider
	now      func() time.Time
	sessions auth.LogoutAllIATStore
}

func NewService(repo outbound.MembershipRepository, jwt outbound.JWTProvider, sessions auth.LogoutAllIATStore) inbound.MembershipUseCase {
	return &service{repo: repo, jwt: jwt, now: time.Now, sessions: sessions}
}

func validActor(claims auth.Claims, admin bool) error {
	if _, err := uuid.Parse(claims.UserID); err != nil {
		return domain.ErrInvalidCredentials
	}
	if _, ok := rbac.ParseRole(string(claims.Role)); !ok || (admin && claims.Role != rbac.RoleAdmin) {
		return domain.ErrForbidden
	}
	return nil
}

func status(user *entity.User, now time.Time) dto.MembershipStatus {
	return dto.MembershipStatus{UserID: user.ID, PremiumUntil: user.PremiumUntil,
		Active: !user.PremiumExpiry().IsZero() && now.Before(user.PremiumExpiry())}
}

func (s *service) GetSelf(ctx context.Context, claims auth.Claims) (dto.MembershipStatus, error) {
	if err := validActor(claims, false); err != nil {
		return dto.MembershipStatus{}, err
	}
	res, err := s.get(ctx, claims.UserID, true)
	if err != nil {
		return dto.MembershipStatus{}, err
	}
	rows, err := s.repo.RecentCheckouts(ctx, claims.UserID, 50)
	if err != nil {
		return dto.MembershipStatus{}, membershipError(err)
	}
	for _, a := range rows {
		if a.PremiumUntil == nil {
			return dto.MembershipStatus{}, domain.ErrInternalServer
		}
		res.Receipts = append(res.Receipts, receipt(&a))
	}
	return res, nil
}

func receipt(a *entity.MembershipAudit) dto.CheckoutReceipt {
	return dto.CheckoutReceipt{ID: a.ID, CreatedAt: a.CreatedAt, PremiumUntil: *a.PremiumUntil}
}

func (s *service) GetAdmin(ctx context.Context, claims auth.Claims, id string) (dto.MembershipStatus, error) {
	if err := validActor(claims, true); err != nil {
		return dto.MembershipStatus{}, err
	}
	return s.get(ctx, id, false)
}

func (s *service) get(ctx context.Context, id string, requireActive bool) (dto.MembershipStatus, error) {
	if _, err := uuid.Parse(id); err != nil {
		return dto.MembershipStatus{}, response.NewAppError(response.CodeBadRequest, "invalid user id", nil)
	}
	user, err := s.repo.GetUser(ctx, id)
	if err != nil {
		return dto.MembershipStatus{}, membershipError(err)
	}
	if requireActive {
		if err := activeAccount(user); err != nil {
			return dto.MembershipStatus{}, err
		}
	}
	return status(user, s.now()), nil
}

func activeAccount(user *entity.User) error {
	if !user.IsActive {
		return domain.ErrUserInactive
	}
	if user.IsSuspended {
		return domain.ErrUserSuspended
	}
	return nil
}

func (s *service) Checkout(ctx context.Context, claims auth.Claims, req dto.CheckoutRequest) (*dto.CheckoutResponse, error) {
	if err := validActor(claims, false); err != nil {
		return nil, err
	}
	if claims.TokenIssuedAt <= 0 {
		return nil, domain.ErrInvalidOrExpiredToken
	}
	if err := expectedActor(claims, req.ExpectedActorID); err != nil {
		return nil, err
	}
	if !req.Confirm {
		return nil, response.NewAppError(response.CodeBadRequest, "mock checkout confirmation is required", nil)
	}
	user, audit, err := s.change(ctx, claims, claims.UserID, req.RequestID, entity.MembershipCheckout)
	if err != nil {
		return nil, err
	}
	// A replay reads the current locked user, not the historic audit expiry.
	// Keep the originating session epoch. Logout-all/suspension that races a
	// blocked checkout must invalidate these credentials too, even if issued later.
	credentials, err := authusecase.IssueCredentials(ctx, s.jwt, user.ID, user.Username, claims.Role, user.PremiumExpiry(), claims.TokenIssuedAt)
	if err != nil {
		return nil, err
	}
	// Check after minting: credentials cannot outlive a revocation that completed
	// while checkout waited. A later revocation still rejects their original iat.
	cutoff, err := s.sessions.GetLogoutAllIAT(ctx, user.ID)
	if err != nil {
		return nil, domain.ErrInternalServer
	}
	if cutoff > 0 && claims.TokenIssuedAt <= cutoff {
		return nil, domain.ErrInvalidOrExpiredToken
	}
	if audit == nil || audit.PremiumUntil == nil {
		return nil, domain.ErrInternalServer
	}
	return &dto.CheckoutResponse{Receipt: receipt(audit), Membership: status(user, s.now()), Credentials: credentials}, nil
}

func (s *service) Grant(ctx context.Context, claims auth.Claims, id string, req dto.MembershipRequest) (dto.MembershipStatus, error) {
	return s.adminChange(ctx, claims, id, req, entity.MembershipGrant)
}

func (s *service) Revoke(ctx context.Context, claims auth.Claims, id string, req dto.MembershipRequest) (dto.MembershipStatus, error) {
	return s.adminChange(ctx, claims, id, req, entity.MembershipRevoke)
}

func (s *service) adminChange(ctx context.Context, claims auth.Claims, id string, req dto.MembershipRequest, action entity.MembershipAction) (dto.MembershipStatus, error) {
	if err := validActor(claims, true); err != nil {
		return dto.MembershipStatus{}, err
	}
	if err := expectedActor(claims, req.ExpectedActorID); err != nil {
		return dto.MembershipStatus{}, err
	}
	user, _, err := s.change(ctx, claims, id, req.RequestID, action)
	if err != nil {
		return dto.MembershipStatus{}, err
	}
	return status(user, s.now()), nil
}

// This is an optimistic UI-scope assertion, never an authority/target selector.
// The authenticated claims remain the sole actor identity.
func expectedActor(claims auth.Claims, expected string) error {
	if expected == "" {
		return nil
	}
	id, err := uuid.Parse(expected)
	if err != nil {
		return response.NewAppError(response.CodeBadRequest, "invalid expected actor", nil)
	}
	actor, _ := uuid.Parse(claims.UserID)
	if id != actor {
		return response.NewAppError(response.CodeConflict, "session changed; reload membership", nil)
	}
	return nil
}

func (s *service) change(ctx context.Context, claims auth.Claims, id, requestID string, action entity.MembershipAction) (*entity.User, *entity.MembershipAudit, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, nil, response.NewAppError(response.CodeBadRequest, "invalid user id", nil)
	}
	if _, err := uuid.Parse(requestID); err != nil {
		return nil, nil, response.NewAppError(response.CodeBadRequest, "invalid request id", nil)
	}
	var committed *entity.MembershipAudit
	var result *entity.User
	err := s.repo.WithLockedUser(ctx, id, func(user *entity.User, writer outbound.MembershipWriter) error {
		if action != entity.MembershipRevoke {
			if err := activeAccount(user); err != nil {
				return err
			}
		}
		prior, err := writer.FindAudit(ctx, claims.UserID, requestID)
		if err != nil {
			return err
		}
		if prior != nil {
			if prior.UserID != user.ID || prior.Action != action {
				return response.NewAppError(response.CodeConflict, "request id is already used for another membership operation", nil)
			}
			committed = prior
			result = user
			return nil
		}
		now := s.now().UTC().Truncate(time.Second)
		audit := &entity.MembershipAudit{ID: uuid.NewString(), RequestID: requestID, ActorID: claims.UserID,
			UserID: id, Action: action, PreviousPremiumUntil: user.PremiumUntil, CreatedAt: now}
		if action == entity.MembershipRevoke {
			user.PremiumUntil = nil
		} else {
			user.RenewPremium(now)
		}
		audit.PremiumUntil = user.PremiumUntil
		user.UpdatedAt = now
		if err := writer.SetPremium(ctx, user); err != nil {
			return err
		}
		if err := writer.AppendAudit(ctx, audit); err != nil {
			return err
		}
		committed = audit
		result = user
		return nil
	})
	if err != nil {
		return nil, nil, membershipError(err)
	}
	return result, committed, nil
}

func membershipError(err error) error {
	var app *response.AppError
	if errors.As(err, &app) {
		return err
	}
	// SQL parameters and account details must not enter logs or HTTP errors.
	return domain.ErrInternalServer
}
