package outbound

import (
	"context"
	"go-judge-system/services/auth/internal/domain/entity"
)

// MembershipWriter participates in the same owning transaction as the user lock.
type MembershipWriter interface {
	FindAudit(context.Context, string, string) (*entity.MembershipAudit, error)
	SetPremium(context.Context, *entity.User) error
	AppendAudit(context.Context, *entity.MembershipAudit) error
}

type MembershipRepository interface {
	RecentCheckouts(context.Context, string, int) ([]entity.MembershipAudit, error)
	GetUser(context.Context, string) (*entity.User, error)
	WithLockedUser(context.Context, string, func(*entity.User, MembershipWriter) error) error
}
