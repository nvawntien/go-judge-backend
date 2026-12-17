package outbound

import (
	"context"

	"go-judge-system/services/auth/internal/domain/analytics"
)

type KPISourceReader interface {
	ReadKPICounts(context.Context, analytics.Interval) (analytics.Counts, error)
}
