package analytics

import (
	"context"
	"errors"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/auth/internal/application/port/inbound"
	"go-judge-system/services/auth/internal/domain"
	d "go-judge-system/services/auth/internal/domain/analytics"
)

type dashboard struct{ source *SourceReport }

func NewDashboard(source *SourceReport) inbound.Dashboard { return dashboard{source} }

func (u dashboard) Report(ctx context.Context, actor auth.Claims, q inbound.DashboardQuery) (d.Report, error) {
	if actor.UserID == "" || !actor.Role.AtLeast(rbac.RoleAdmin) {
		return d.Report{}, domain.ErrForbidden
	}
	report, err := u.source.Execute(ctx, q.Month)
	if errors.Is(err, d.ErrInvalidMonth) {
		return d.Report{}, response.NewAppError(response.CodeBadRequest, "Expected an elapsed UTC month in YYYY-MM format", nil)
	}
	if err != nil {
		return d.Report{}, response.NewAppError(response.CodeServiceUnavailable, "Auth metrics unavailable", nil)
	}
	return report, nil
}
