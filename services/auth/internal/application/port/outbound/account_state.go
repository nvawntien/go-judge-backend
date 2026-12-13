package outbound

import (
	"context"

	"github.com/google/uuid"
	"go-judge-system/services/auth/internal/domain/accountstate"
)

type CurrentAccountStateReader interface {
	ReadCurrentAccountState(context.Context, uuid.UUID) (accountstate.Current, error)
}
