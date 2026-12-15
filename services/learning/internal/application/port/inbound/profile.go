package inbound

import (
	"context"
	"go-judge-system/services/learning/internal/domain"
)

type ProfileReader interface {
	Profile(context.Context, domain.Actor) (domain.ProfileActivity, error)
}
