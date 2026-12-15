package admin

import (
	"context"
	"go-judge-system/pkg/auth"
	"go-judge-system/services/problem/internal/domain"
)

type DashboardQuery struct {
	Month string `form:"month" binding:"required"`
}
type Dashboard interface {
	Report(context.Context, auth.Claims, DashboardQuery) (domain.ProblemMetrics, error)
}
