package admin

import (
	"context"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	inbound "go-judge-system/services/submission/internal/application/port/inbound/admin"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"go-judge-system/services/submission/internal/domain"
	"strings"
	"time"
)

type dashboard struct {
	reader outbound.DashboardReader
	now    func() time.Time
}

func NewDashboard(r outbound.DashboardReader) inbound.Dashboard { return dashboard{r, time.Now} }
func (u dashboard) Report(ctx context.Context, a auth.Claims, q inbound.DashboardQuery) (domain.SubmissionMetrics, error) {
	var empty domain.SubmissionMetrics
	if strings.TrimSpace(a.UserID) == "" || !a.Role.AtLeast(rbac.RoleAdmin) {
		return empty, domain.ErrSubmissionForbidden
	}
	start, err := time.Parse("2006-01", q.Month)
	now := u.now().UTC()
	if err != nil || start.Year() < 1 || start.After(now) {
		return empty, response.NewAppError(response.CodeBadRequest, "Invalid UTC month", nil)
	}
	end := start.AddDate(0, 1, 0)
	if end.After(now) {
		end = now
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	m, err := u.reader.ReadSubmissions(ctx, start, end)
	if err != nil || m.Accepted < 0 || m.Accepted > m.Total || m.DSA < 0 || m.Beyond < 0 || m.Unclassified < 0 || m.DSA+m.Beyond+m.Unclassified != m.Total {
		return empty, response.NewAppError(response.CodeServiceUnavailable, "Submission metrics unavailable", nil)
	}
	m.Start, m.End = start, end
	return m, nil
}
