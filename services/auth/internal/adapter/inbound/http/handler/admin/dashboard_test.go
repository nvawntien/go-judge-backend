package admin

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/middleware"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/auth/internal/application/port/inbound"
	"go-judge-system/services/auth/internal/domain/analytics"
)

type dashboardSpy struct{ month string }

func (s *dashboardSpy) Report(_ context.Context, _ auth.Claims, q inbound.DashboardQuery) (analytics.Report, error) {
	s.month = q.Month
	return analytics.Report{Counts: analytics.Counts{AccountsCreated: 4}}, nil
}
func TestDashboardOnlyBindsAdminMonth(t *testing.T) {
	gin.SetMode(gin.TestMode)
	spy := new(dashboardSpy)
	r := gin.New()
	actor := auth.Claims{UserID: "private-test-id", Role: rbac.RoleModerator}
	r.GET("/admin/kpi/auth", func(c *gin.Context) { auth.SetClaims(c, actor) }, middleware.RequireRole(rbac.RoleAdmin), NewDashboardHandler(spy).Get)
	request := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/admin/kpi/auth?month=2026-12", nil))
		return w
	}
	if w := request(); w.Code != 403 || spy.month != "" {
		t.Fatal("moderator read")
	}
	actor.Role = rbac.RoleAdmin
	w := request()
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || spy.month != "2026-12" || !strings.Contains(w.Body.String(), `"accounts_created":4`) || strings.Contains(w.Body.String(), actor.UserID) {
		t.Fatal("aggregate contract")
	}
}
