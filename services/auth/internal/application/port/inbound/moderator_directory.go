package inbound

import (
	"context"
	"go-judge-system/services/auth/internal/domain/directory"
)

type ListDigestRecipientsUseCase interface {
	Execute(context.Context, string, directory.Request) (directory.Page, error)
}
