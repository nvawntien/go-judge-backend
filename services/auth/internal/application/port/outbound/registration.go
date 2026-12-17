package outbound

import (
	"context"

	"go-judge-system/services/auth/internal/domain/entity"
)

// RegistrationRepository owns public signup only. Staff and benchmark creation
// use the ordinary user repository and do not enter registration cohorts.
type RegistrationRepository interface {
	CreateUser(context.Context, *entity.User) error
	GetUserByEmail(context.Context, string) (*entity.User, error)
	GetUserByUsername(context.Context, string) (*entity.User, error)
}
