package http

import (
	"context"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/analytics/internal/application"
	"go-judge-system/services/analytics/internal/domain"
	"net/http/httptest"
	"testing"
)

type store struct{ calls int }

func (*store) Apply(context.Context, domain.Activity) error { panic("write") }
func (s *store) Read(_ context.Context, i domain.Interval) (domain.Report, error) {
	s.calls++
	return domain.Report{Interval: i}, nil
}
func TestRoleAndInterval(t *testing.T) {
	for _, tc := range []struct {
		role rbac.Role
		q    string
		want int
	}{
		{"", "2025-01", 401}, {rbac.RoleUser, "2025-01", 403}, {rbac.RoleModerator, "2025-01", 403}, {rbac.RoleAdmin, "2025-13", 400}, {rbac.RoleAdmin, "2025-01&month=2025-02", 400}, {rbac.RoleAdmin, "2025-01", 200},
	} {
		s := new(store)
		router := NewRouter(func(c *gin.Context) {
			if tc.role != "" {
				auth.SetClaims(c, auth.Claims{Role: tc.role})
			}
		}, Handler{application.New(s)})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", "/api/v1/admin/kpi/activity?month="+tc.q, nil))
		if w.Code != tc.want || w.Header().Get("Cache-Control") != "no-store" || (s.calls == 1) != (tc.want == 200) {
			t.Fatal(tc, w.Code, s.calls)
		}
	}
}
