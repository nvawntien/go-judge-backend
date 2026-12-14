package membership

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/middleware"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/auth/internal/application/dto"
)

type fakeMembership struct{ calls int }

func (s *fakeMembership) GetSelf(context.Context, auth.Claims) (dto.MembershipStatus, error) {
	s.calls++
	return dto.MembershipStatus{}, nil
}
func (s *fakeMembership) GetAdmin(context.Context, auth.Claims, string) (dto.MembershipStatus, error) {
	s.calls++
	return dto.MembershipStatus{}, nil
}
func (s *fakeMembership) Grant(context.Context, auth.Claims, string, dto.MembershipRequest) (dto.MembershipStatus, error) {
	s.calls++
	return dto.MembershipStatus{}, nil
}
func (s *fakeMembership) Revoke(context.Context, auth.Claims, string, dto.MembershipRequest) (dto.MembershipStatus, error) {
	s.calls++
	return dto.MembershipStatus{}, nil
}
func (s *fakeMembership) Checkout(context.Context, auth.Claims, dto.CheckoutRequest) (*dto.CheckoutResponse, error) {
	s.calls++
	return &dto.CheckoutResponse{Credentials: &dto.LoginResponse{AccessToken: "synthetic-access", RefreshToken: "synthetic-refresh", AccessExpire: 900, RefreshExpire: 3600}}, nil
}

func TestMembershipHTTPPayloadAndCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name, body, contentType string
		want, calls             int
	}{
		{"confirmed", `{"request_id":"12345678-1234-4234-8234-123456789abc","confirm":true}`, "application/json", 200, 1},
		{"unknown_fields", `{"confirm":true,"premium_until":"tomorrow"}`, "application/json", 400, 0},
		{"payment_fields", `{"confirm":true,"card_number":"synthetic","cvv":"demo"}`, "application/json", 400, 0},
		{"multiple_values", `{} {}`, "application/json", 400, 0},
		{"wrong_type", `{"confirm":"true"}`, "application/json", 400, 0},
		{"broken_json", `{`, "application/json", 400, 0},
		{"simple_request", `{}`, "text/plain", 400, 0},
		{"bounded_payload", strings.Repeat(" ", 4096) + `{}`, "application/json", 400, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &fakeMembership{}
			h := NewHandler(s)
			r := gin.New()
			r.Use(func(c *gin.Context) { auth.SetClaims(c, auth.Claims{UserID: "fixture-user", Role: rbac.RoleUser}) })
			r.POST("/checkout", h.Checkout)
			req := httptest.NewRequest(http.MethodPost, "/checkout", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", tc.contentType)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != tc.want || s.calls != tc.calls {
				t.Fatalf("status/calls=%d/%d", w.Code, s.calls)
			}
			if w.Header().Get("Cache-Control") != "private, no-store" {
				t.Fatal("membership response is cacheable")
			}
			if tc.want == 200 {
				cookies := w.Result().Cookies()
				if len(cookies) != 2 {
					t.Fatal("checkout must update both credential cookies")
				}
				for _, cookie := range cookies {
					if !cookie.HttpOnly || cookie.Path != "/" || cookie.MaxAge <= 0 {
						t.Fatal("credential cookie contract changed")
					}
				}
			}
		})
	}
}

func TestMembershipHTTPRequiresClaimsAndAdminRole(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, role := range []rbac.Role{"", rbac.RoleUser, rbac.RoleModerator, rbac.RoleAdmin} {
		t.Run(string(role), func(t *testing.T) {
			s := &fakeMembership{}
			h := NewHandler(s)
			r := gin.New()
			if role != "" {
				r.Use(func(c *gin.Context) { auth.SetClaims(c, auth.Claims{UserID: "fixture", Role: role}) })
			}
			r.GET("/self", h.Self)
			r.GET("/admin", middleware.RequireRole(rbac.RoleAdmin), h.Admin)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/admin", nil))
			if role == rbac.RoleAdmin {
				if w.Code != 200 || s.calls != 1 {
					t.Fatal("admin denied")
				}
			} else if w.Code == 200 || s.calls != 0 {
				t.Fatal("unauthorized admin read reached application")
			}
			if role == "" {
				w = httptest.NewRecorder()
				r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/self", nil))
				if w.Code != 401 || s.calls != 0 {
					t.Fatal("missing claims accepted")
				}
			}
		})
	}
}
