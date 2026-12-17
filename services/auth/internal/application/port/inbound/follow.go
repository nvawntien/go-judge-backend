package inbound

import (
	"context"
	"go-judge-system/pkg/auth"
	"go-judge-system/services/auth/internal/application/dto"
)

type Follow interface {
	State(context.Context, auth.Claims, dto.FollowTarget) (dto.FollowState, error)
	Add(context.Context, auth.Claims, dto.FollowTarget) (dto.FollowState, error)
	Remove(context.Context, auth.Claims, dto.FollowTarget) (dto.FollowState, error)
	List(context.Context, dto.FollowTarget, dto.ConnectionQuery) (dto.Connections, error)
}
