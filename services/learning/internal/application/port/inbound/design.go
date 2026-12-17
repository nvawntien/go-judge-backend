package inbound

import (
	"context"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/domain"
)

type Studio interface {
	Browse(context.Context, domain.Actor, string, string) (dto.Studio, error)
	Execute(context.Context, domain.Actor, dto.DesignCommand) error
}
