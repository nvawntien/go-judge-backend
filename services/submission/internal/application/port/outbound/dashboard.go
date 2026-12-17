package outbound

import (
	"context"
	"go-judge-system/services/submission/internal/domain"
	"time"
)

type DashboardReader interface {
	ReadSubmissions(context.Context, time.Time, time.Time) (domain.SubmissionMetrics, error)
}
