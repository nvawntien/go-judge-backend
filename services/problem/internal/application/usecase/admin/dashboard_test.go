package admin

import (
	"context"
	"errors"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	inbound "go-judge-system/services/problem/internal/application/port/inbound/admin"
	"go-judge-system/services/problem/internal/domain"
	"testing"
	"time"
)

type metricRead func(context.Context, time.Time, time.Time) (domain.ProblemMetrics, error)

func (f metricRead) ReadProblems(c context.Context, a, b time.Time) (domain.ProblemMetrics, error) {
	return f(c, a, b)
}

func TestDashboardScope(t *testing.T) {
	now := time.Date(2026, 2, 1, 1, 0, 0, 0, time.UTC)
	calls := 0
	var result domain.ProblemMetrics
	u := dashboard{metricRead(func(ctx context.Context, a, b time.Time) (domain.ProblemMetrics, error) {
		calls++
		if _, ok := ctx.Deadline(); !ok || a.Day() != 1 || a.Hour() != 0 || a.Location() != time.UTC || b.After(now) {
			t.Fatal("bounds")
		}
		return result, nil
	}), func() time.Time { return now }}
	q := inbound.DashboardQuery{Month: "2026-02"}
	ctx := context.Background()
	for _, a := range []auth.Claims{{Role: rbac.RoleAdmin}, {UserID: "a", Role: rbac.RoleModerator}, {UserID: "b", Role: rbac.RoleUser}} {
		if _, err := u.Report(ctx, a, q); !errors.Is(err, domain.ErrForbidden) {
			t.Fatal("unauthorized")
		}
	}
	a := auth.Claims{UserID: "a", Role: rbac.RoleAdmin}
	if _, err := u.Report(ctx, a, inbound.DashboardQuery{Month: "2026-03"}); err == nil || calls != 0 {
		t.Fatal("invalid request reached adapter")
	}
	m, err := u.Report(ctx, a, q)
	if err != nil || m.Decisions != 0 || !m.End.Equal(now) {
		t.Fatal("empty", m, err)
	}
	result = domain.ProblemMetrics{Decisions: 4, Broken: 2, DSA: 1, Beyond: 2, ReviewSeconds: 15}
	m, err = u.Report(ctx, a, inbound.DashboardQuery{Month: "2026-01"})
	if err != nil || m.End != now.Add(-time.Hour) || m.Decisions != 4 {
		t.Fatal(m, err)
	}
	result.Broken = 5
	if _, err = u.Report(ctx, a, q); err == nil {
		t.Fatal("inconsistent ratio")
	}
}
