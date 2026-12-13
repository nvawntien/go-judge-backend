package review

import (
	"context"
	"go-judge-system/services/problem/internal/application/dto"
	"go-judge-system/services/problem/internal/domain/moderationdetail"
)

type GetModerationDecisionUseCase interface {
	Get(context.Context, moderationdetail.Actor, string, string) (dto.ModerationDetail, error)
}
