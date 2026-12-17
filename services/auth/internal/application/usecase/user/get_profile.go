package user

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/application/dto"
	"go-judge-system/services/auth/internal/application/port/inbound"
	"go-judge-system/services/auth/internal/application/port/outbound"
	"go-judge-system/services/auth/internal/domain"
)

type getProfileUseCase struct {
	userRepo outbound.UserRepository
}

func NewGetProfileUseCase(userRepo outbound.UserRepository) inbound.GetProfileUseCase {
	return &getProfileUseCase{userRepo: userRepo}
}

func (uc *getProfileUseCase) Execute(ctx context.Context, req dto.GetProfileRequest) (dto.GetProfileResponse, error) {
	user, err := uc.userRepo.GetUserByUsername(ctx, req.Username)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) {
			return dto.GetProfileResponse{}, domain.ErrUserNotFound
		}
		return dto.GetProfileResponse{}, domain.ErrInternalServer.Wrap(err)
	}
	if user == nil {
		return dto.GetProfileResponse{}, domain.ErrInternalServer
	}
	if !user.IsActive || user.IsSuspended {
		return dto.GetProfileResponse{}, domain.ErrUserNotFound
	}
	// This is an owning public identifier, never a browser credential or grant.
	// Validate only after visibility so hidden accounts retain the same outcome.
	id, err := uuid.Parse(user.ID)
	if err != nil || id == uuid.Nil || id.String() != user.ID {
		return dto.GetProfileResponse{}, domain.ErrInternalServer
	}

	return toGetProfileResponse(user), nil
}
