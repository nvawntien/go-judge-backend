package inbound

import (
	"context"
	"go-judge-system/pkg/auth"
	"go-judge-system/services/auth/internal/domain/analytics"
)

type DashboardQuery struct {
	Month string `form:"month" binding:"required"`
}
type Dashboard interface {
	Report(context.Context, auth.Claims, DashboardQuery) (analytics.Report, error)
}
