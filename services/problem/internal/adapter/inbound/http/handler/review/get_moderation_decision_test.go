package review

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/dto"
	"go-judge-system/services/problem/internal/domain/moderationdetail"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const httpReview = "11111111-1111-4111-8111-111111111111"
const httpDecision = "22222222-2222-4222-8222-222222222222"

type historyGetFunc func(context.Context, moderationdetail.Actor, string, string) (dto.ModerationDetail, error)

func (f historyGetFunc) Get(ctx context.Context, a moderationdetail.Actor, r, d string) (dto.ModerationDetail, error) {
	return f(ctx, a, r, d)
}
func detailHTTP(t *testing.T, claims bool, review string, uc historyGetFunc) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	called := false
	h := NewGetModerationDecisionHandler(historyGetFunc(func(ctx context.Context, a moderationdetail.Actor, r, d string) (dto.ModerationDetail, error) {
		called = true
		return uc(ctx, a, r, d)
	}))
	router := gin.New()
	if claims {
		router.Use(func(c *gin.Context) {
			auth.SetClaims(c, auth.Claims{UserID: "55555555-5555-4555-8555-555555555555", Role: rbac.RoleUser, TokenIssuedAt: 101, PremiumUntil: time.Unix(123456789, 0)})
			c.Next()
		})
	}
	// Test-only routing; production registration is deliberately absent.
	router.GET("/content-reviews/:review_id/decisions/:decision_id", h.Handle)
	req := httptest.NewRequest(http.MethodGet, "/content-reviews/"+review+"/decisions/"+httpDecision, nil)
	req.Header.Set("X-User-ID", "55555555-5555-4555-8555-555555555555")
	req.Header.Set("X-Role", "admin")
	req.Header.Set("X-User-Premium-Until", "253402300799")
	out := httptest.NewRecorder()
	router.ServeHTTP(out, req)
	return out, called
}
func TestModerationDetailHTTPRequiresTrustedClaims(t *testing.T) {
	uc := historyGetFunc(func(context.Context, moderationdetail.Actor, string, string) (dto.ModerationDetail, error) {
		t.Fatal("untrusted request entered application")
		return dto.ModerationDetail{}, nil
	})
	out, called := detailHTTP(t, false, httpReview, uc)
	if out.Code != 401 || called || out.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("raw headers established identity")
	}
	out, called = detailHTTP(t, true, "invalid", uc)
	if out.Code != 400 || called {
		t.Fatal("invalid ID entered application")
	}
}
func TestModerationDetailHTTPMinimizedPlainText(t *testing.T) {
	reason := "<script>private plain text</script>"
	out, called := detailHTTP(t, true, httpReview, func(_ context.Context, a moderationdetail.Actor, r, d string) (dto.ModerationDetail, error) {
		if a.Role != rbac.RoleUser || !a.PremiumUntil.Equal(time.Unix(123456789, 0)) || r != httpReview || d != httpDecision {
			t.Fatal("claim/path binding lost")
		}
		return dto.ModerationDetail{ReviewID: r, DecisionID: d, ContentKind: "problem", Subject: "9223372036854775807", Decision: "rejected", ReasonCategory: "quality", Reason: &reason, DecidedAt: "2026-12-10T02:00:00Z"}, nil
	})
	if !called || out.Code != 200 || out.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("success envelope/cache")
	}
	var body struct {
		Status string                 `json:"status"`
		Code   int                    `json:"code"`
		Msg    string                 `json:"msg"`
		Data   map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(out.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Status != "success" || body.Code != 20000 || body.Msg != "" || body.Data["reason"] != reason || body.Data["subject"] != "9223372036854775807" || body.Data["comment"] != nil || len(body.Data) != 9 {
		t.Fatalf("response fields: %s", out.Body.String())
	}
	for _, key := range []string{"author_id", "revision_id", "content_id", "title", "source", "testcases", "staff"} {
		if _, exists := body.Data[key]; exists {
			t.Fatalf("overbroad field %s", key)
		}
	}
}
func TestModerationDetailHTTPErrorsNeverExposeData(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   int
	}{
		{moderationdetail.ErrInvalid, 400, 40000}, {moderationdetail.ErrUnauthorized, 401, 40100},
		{moderationdetail.ErrForbidden, 403, 40300}, {moderationdetail.ErrNotFound, 404, 40400},
		{moderationdetail.ErrUnavailable, 503, 50300}, {context.Canceled, 503, 50300}, {context.DeadlineExceeded, 503, 50300}, {errors.New("private driver reason"), 500, 50000},
	}
	for _, tc := range cases {
		out, _ := detailHTTP(t, true, httpReview, func(context.Context, moderationdetail.Actor, string, string) (dto.ModerationDetail, error) {
			return dto.ModerationDetail{ReviewID: httpReview}, tc.err
		})
		var body map[string]interface{}
		if err := json.Unmarshal(out.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if out.Code != tc.status || body["code"] != float64(tc.code) || body["status"] != "error" || len(body) != 3 || out.Header().Get("Cache-Control") != "no-store" || strings.Contains(out.Body.String(), "private") {
			t.Fatalf("unsafe error: %s", out.Body.String())
		}
	}
}
