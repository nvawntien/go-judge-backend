package outbound

import (
	"context"
	"go-judge-system/services/problem/internal/domain"
	"time"
)

type DashboardReader interface {
	ReadProblems(context.Context, time.Time, time.Time) (domain.ProblemMetrics, error)
}
