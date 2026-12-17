package http

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/problem/internal/adapter/inbound/http/handler"
	"go-judge-system/services/problem/internal/application/dto"
	statement "go-judge-system/services/problem/internal/application/usecase/contestreservation"
	"go.uber.org/zap"
)

type routedStatement struct{ calls int }

func (s *routedStatement) Execute(_ context.Context, claims auth.Claims, p statement.StatementParams) (dto.ProblemDetailResponse, error) {
	s.calls++
	return dto.ProblemDetailResponse{ProblemResponse: dto.ProblemResponse{ID: p.ProblemID, Title: claims.Username}}, nil
}

func TestContestStatementRouterAuthenticationAndStartupBinding(t *testing.T) {
	const path = "/api/v1/contests/22222222-2222-4222-8222-222222222222/problems/9007199254740993/statement"
	for _, configured := range []bool{false, true} {
		r := NewRouter(&handler.UserHandler{}, &handler.AdminHandler{}, func(c *gin.Context) {
			// Fixture stands in for the existing verified auth middleware. Raw
			// X-User-* headers alone never create a typed verified identity.
			if c.GetHeader("Authorization") == "fixture-verified" {
				auth.SetClaims(c, auth.Claims{UserID: "11111111-1111-4111-8111-111111111111", Username: "registered", Role: rbac.RoleUser})
			}
			if c.GetHeader("Authorization") == "fixture-invalid-role" {
				auth.SetClaims(c, auth.Claims{UserID: "11111111-1111-4111-8111-111111111111", Username: "registered", Role: "invalid"})
			}
			if c.GetHeader("Authorization") == "fixture-auth-unavailable" {
				response.HandleError(c, response.NewAppError(response.CodeServiceUnavailable, "auth unavailable", nil))
				c.Abort()
			}
		}, zap.NewNop())
		uc := &routedStatement{}
		if configured {
			if err := r.ConfigureContestStatement(uc); err != nil {
				t.Fatal(err)
			}
			if err := r.ConfigureContestStatement(uc); err == nil {
				t.Fatal("duplicate binding accepted")
			}
		}
		r.SetupRoutes()
		if err := r.ConfigureContestStatement(uc); err == nil {
			t.Fatal("binding after route registration accepted")
		}
		for _, verified := range []bool{false, true} {
			req := httptest.NewRequest("GET", path, nil)
			req.Header.Set("X-User-ID", "11111111-1111-4111-8111-111111111111")
			req.Header.Set("X-User-Role", "admin")
			if verified {
				req.Header.Set("Authorization", "fixture-verified")
			}
			w := httptest.NewRecorder()
			r.engine.ServeHTTP(w, req)
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("statement status %d is cacheable", w.Code)
			}
			want := 401
			if verified {
				want = 503
				if configured {
					want = 200
				}
			}
			if w.Code != want {
				t.Fatalf("configured=%t verified=%t: status=%d body=%s", configured, verified, w.Code, w.Body.String())
			}
		}
		for authorization, want := range map[string]int{"fixture-invalid-role": 403, "fixture-auth-unavailable": 503} {
			req := httptest.NewRequest("GET", path, nil)
			req.Header.Set("Authorization", authorization)
			w := httptest.NewRecorder()
			r.engine.ServeHTTP(w, req)
			if w.Code != want || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("middleware %s: status=%d cache=%q", authorization, w.Code, w.Header().Get("Cache-Control"))
			}
		}
		wantCalls := 0
		if configured {
			wantCalls = 1
		}
		if uc.calls != wantCalls {
			t.Fatalf("authority calls=%d want=%d", uc.calls, wantCalls)
		}
	}
}
