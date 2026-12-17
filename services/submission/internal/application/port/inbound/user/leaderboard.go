package user

import (
	"context"

	"go-judge-system/pkg/auth"
	"go-judge-system/services/submission/internal/application/dto"
)

type Leaderboard interface {
	Execute(context.Context, auth.Claims, dto.BoardQuery) (dto.Leaderboard, error)
}
