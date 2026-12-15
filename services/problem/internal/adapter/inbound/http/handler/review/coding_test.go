package review

import (
	"context"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/usecase/community"
	d "go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"net/http/httptest"
	"strings"
	"testing"
)

type codingCall struct {
	calls int
	actor string
}

func (s *codingCall) Submit(_ context.Context, a community.Actor, in community.CodingRequest) (d.Outcome, error) {
	s.calls++
	s.actor = a.ID
	if in.ProblemID != 11 || in.Source != "private program" || in.Language != "GO" || in.CommandID != authorQuizID {
		return d.Outcome{}, d.ErrInvalid
	}
	return d.Outcome{ID: staffHTTPID}, nil
}

func TestCodingTransport(t *testing.T) {
	gin.SetMode(gin.TestMode)
	valid := `{"command_id":"` + authorQuizID + `","language":"GO","source":"private program"}`
	for _, tc := range []struct {
		body  string
		guest bool
		code  int
	}{
		{valid, true, 401},
		{strings.Replace(valid, "{", `{"author":"spoof",`, 1), false, 400},
		{strings.Replace(valid, "{", `{"source":"changed",`, 1), false, 400},
		{valid + "{}", false, 400},
		{valid, false, 200},
	} {
		s := new(codingCall)
		h := CodingHandler{Service: s}
		router := gin.New()
		router.POST("/:problem_id", func(c *gin.Context) {
			if !tc.guest {
				auth.SetClaims(c, auth.Claims{UserID: staffHTTPID, Role: rbac.RoleUser})
			}
			h.Submit(c)
		})
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("POST", "/11", strings.NewReader(tc.body)))
		if w.Code != tc.code || strings.Contains(w.Body.String(), "private program") {
			t.Fatal("response", w.Code)
		}
		if tc.code == 200 {
			if s.calls != 1 || s.actor != staffHTTPID || !strings.Contains(w.Body.String(), "review_id") {
				t.Fatal("actor or response")
			}
		} else if s.calls != 0 {
			t.Fatal("invalid input reached service")
		}
	}
}
