package analytics

import (
	"context"
	"errors"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/auth/internal/application/port/inbound"
	"go-judge-system/services/auth/internal/domain"
	d "go-judge-system/services/auth/internal/domain/analytics"
	"testing"
	"time"
)

func TestDashboardLimitsAggregateReads(t *testing.T) {
	now := time.Date(2026, 12, 15, 1, 2, 3, 0, time.UTC)
	calls := 0
	h := NewDashboard(NewSourceReport(readerFunc(func(_ context.Context, window d.Interval) (d.Counts, error) {
		calls++
		if !window.EndExclusive.Equal(now) {
			t.Fatal(window)
		}
		return d.Counts{}, nil
	}), func() time.Time { return now }))
	q := inbound.DashboardQuery{Month: "2026-12"}
	for _, a := range []auth.Claims{{}, {Role: rbac.RoleAdmin}, {UserID: "learner", Role: rbac.RoleUser}, {UserID: "mod", Role: rbac.RoleModerator}} {
		if _, err := h.Report(context.Background(), a, q); !errors.Is(err, domain.ErrForbidden) {
			t.Fatal("unauthorized aggregate read")
		}
	}
	admin := auth.Claims{UserID: "admin", Role: rbac.RoleAdmin}
	if _, err := h.Report(context.Background(), admin, inbound.DashboardQuery{Month: "2027-01"}); err == nil || calls != 0 {
		t.Fatal("future month reached storage")
	}
	result, err := h.Report(context.Background(), admin, q)
	if err != nil || calls != 1 || result.AccountsCreated != 0 || result.PremiumConversion.Available {
		t.Fatal("empty-data behavior", err)
	}
}
