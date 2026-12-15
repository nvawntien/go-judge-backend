package http

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/contest/internal/application"
)

func TestFocusRejectsIdentityInjectionAndLearnerReview(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := NewRouter(Services{ProtectedReady: true, Focus: &application.Focus{}}, func(c *gin.Context) { auth.SetClaims(c, auth.Claims{UserID: contractUserID, Role: rbac.RoleUser}) }, nil)
	for _, tc := range []struct {
		method, path, body string
		code               int
	}{
		{"GET", "/api/v1/moderation/contests/" + contractContestID + "/tab-switches", "", 403},
		{"POST", "/api/v1/contests/" + contractContestID + "/tab-switches", `{"event_id":"` + contractContestID + `","user_id":"` + contractUserID + `"}`, 400},
		{"POST", "/api/v1/contests/" + contractContestID + "/tab-switches", `{"event_id":"bad"}`, 400},
	} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, r)
		if w.Code != tc.code || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("got %d want %d", w.Code, tc.code)
		}
	}
}
