package user

import (
	"context"
	"errors"
	"strings"

	"go-judge-system/services/auth/internal/application/dto"
	"go-judge-system/services/auth/internal/application/port/inbound"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain"
)

type resolvePublicUserUseCase struct {
	userRepo outbound.UserRepository
}

func NewResolvePublicUserUseCase(userRepo outbound.UserRepository) inbound.ResolvePublicUserUseCase {
	return &resolvePublicUserUseCase{userRepo: userRepo}
}

func (uc *resolvePublicUserUseCase) Execute(
	ctx context.Context,
	req dto.ResolvePublicUserRequest,
) (dto.ResolvePublicUserResponse, error) {
	if len(req.Usernames) > 0 {
		if req.Username != "" || len(req.Usernames) > 20 {
			return dto.ResolvePublicUserResponse{}, domain.ErrUserNotFound
		}
		wanted := map[string]bool{}
		for _, name := range req.Usernames {
			if name == "" || strings.TrimSpace(name) != name || len(name) > 255 || wanted[name] {
				return dto.ResolvePublicUserResponse{}, domain.ErrUserNotFound
			}
			wanted[name] = true
		}
		matches, err := uc.userRepo.SearchPublicUsers(ctx, outbound.SearchPublicUsersFilter{ExactUsernames: req.Usernames, Limit: len(wanted)})
		if err != nil {
			return dto.ResolvePublicUserResponse{}, domain.ErrInternalServer.Wrap(err)
		}
		result := dto.ResolvePublicUserResponse{}
		for _, user := range matches.Items {
			if user != nil && user.IsActive && !user.IsSuspended && user.ID != "" && wanted[user.Username] {
				result.Visible = append(result.Visible, dto.VisibleIdentity{UserID: user.ID, Username: user.Username})
				delete(wanted, user.Username)
			}
		}
		return result, nil
	}
	username := strings.TrimSpace(req.Username)
	if username == "" {
		return dto.ResolvePublicUserResponse{}, domain.ErrUserNotFound
	}

	user, err := uc.userRepo.GetUserByUsername(ctx, username)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return dto.ResolvePublicUserResponse{}, domain.ErrUserNotFound
		}
		return dto.ResolvePublicUserResponse{}, domain.ErrInternalServer.Wrap(err)
	}
	if !user.IsActive || user.IsSuspended {
		return dto.ResolvePublicUserResponse{}, domain.ErrUserNotFound
	}

	return dto.ResolvePublicUserResponse{UserID: user.ID, Username: user.Username}, nil
}
