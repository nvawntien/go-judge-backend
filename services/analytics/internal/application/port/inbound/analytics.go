package inbound

import (
	"context"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/analytics/internal/domain"
)

type Analytics interface {
	Observe(context.Context, domain.Activity) error
	Report(context.Context, rbac.Role, string) (domain.Report, error)
}
