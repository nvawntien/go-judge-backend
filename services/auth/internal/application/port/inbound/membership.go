package inbound

import (
	"context"
	"go-judge-system/pkg/auth"
	"go-judge-system/services/auth/internal/application/dto"
)

type MembershipUseCase interface {
	GetSelf(context.Context, auth.Claims) (dto.MembershipStatus, error)
	GetAdmin(context.Context, auth.Claims, string) (dto.MembershipStatus, error)
	Checkout(context.Context, auth.Claims, dto.CheckoutRequest) (*dto.CheckoutResponse, error)
	Grant(context.Context, auth.Claims, string, dto.MembershipRequest) (dto.MembershipStatus, error)
	Revoke(context.Context, auth.Claims, string, dto.MembershipRequest) (dto.MembershipStatus, error)
}
