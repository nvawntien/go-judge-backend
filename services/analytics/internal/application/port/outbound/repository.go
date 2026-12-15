package outbound

import (
	"context"
	"go-judge-system/services/analytics/internal/domain"
)

type Repository interface {
	Apply(context.Context, domain.Activity) error
	Read(context.Context, domain.Interval) (domain.Report, error)
}
