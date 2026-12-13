package http

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"go-judge-system/pkg/middleware"
	"go-judge-system/services/problem/internal/adapter/inbound/http/handler/review"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"go.uber.org/zap"
)

const communityRouteReview = "bc000000-0000-4000-8000-000000000001"
const communityRouteCommand = "bc000000-0000-4000-8000-000000000002"
const communityRouteStaff = "bc000000-0000-4000-8000-000000000003"

type communityRouteSessions struct {
	cutoff int64
	err    error
	cancel context.CancelFunc
}

func (s *communityRouteSessions) GetLogoutAllIAT(context.Context, string) (int64, error) {
	if s.cancel != nil {
		s.cancel()
	}
	return s.cutoff, s.err
}
func (s *communityRouteSessions) SetLogoutAllIAT(context.Context, string, int64) error { return nil }

type communityRouteModeration struct{ calls int }

func (s *communityRouteModeration) Claim(_ context.Context, a community.Actor, c, r string) (reviewlifecycle.Outcome, error) {
	s.calls++
	return reviewlifecycle.Outcome{ID: r}, nil
}
func (s *communityRouteModeration) Decide(context.Context, community.Actor, string, string, reviewlifecycle.Decision) (reviewlifecycle.Outcome, error) {
	s.calls++
	return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
}
func TestCommunityRoutesPreserveSessionAuthAndNoStore(t *testing.T) {
	sessions := &communityRouteSessions{}
	service := &communityRouteModeration{}
	router := NewRouterWithMetrics(nil, nil, middleware.NewAuthMiddleware(sessions), zap.NewNop(), nil)
	path := "/api/v1/content-reviews/" + communityRouteReview + "/claim"
	request := func(role string, authenticated bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", path, strings.NewReader(fmt.Sprintf(`{"command_id":%q}`, communityRouteCommand)))
		if authenticated {
			req.Header.Set("X-User-ID", communityRouteStaff)
			req.Header.Set("X-Role", role)
			req.Header.Set("X-Token-Iat", "100")
		}
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)
		return w
	}
	if w := request("moderator", true); w.Code != 404 {
		t.Fatal("default registered moderation", w.Code)
	}
	if err := router.RegisterCommunityModerationRoutes(review.NewModerationHandler(service)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		role          string
		authenticated bool
		cutoff        int64
		status        int
	}{{"", false, 0, 401}, {"user", true, 0, 403}, {"owner", true, 0, 403}, {"moderator", true, 100, 401}, {"moderator", true, 0, 200}, {"admin", true, 0, 200}} {
		sessions.cutoff = tc.cutoff
		w := request(tc.role, tc.authenticated)
		if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Code, w.Header(), w.Body)
		}
	}
	if service.calls != 2 {
		t.Fatal("unauthorized invocation", service.calls)
	}
}
func TestCommunityRoutesRefuseMissingWiring(t *testing.T) {
	if err := (*Router)(nil).RegisterCommunityModerationRoutes(review.NewModerationHandler(&communityRouteModeration{})); err == nil {
		t.Fatal("nil router registered")
	}
	router := NewRouterWithMetrics(nil, nil, nil, zap.NewNop(), nil)
	if err := router.RegisterCommunityModerationRoutes(review.NewModerationHandler(&communityRouteModeration{})); err == nil {
		t.Fatal("nil auth registered")
	}
	router = NewRouterWithMetrics(nil, nil, middleware.NewAuthMiddleware(&communityRouteSessions{}), zap.NewNop(), nil)
	if err := router.RegisterCommunityModerationRoutes(nil); err == nil {
		t.Fatal("nil handler registered")
	}
	if len(router.engine.Routes()) != 0 {
		t.Fatal("partial registration")
	}
}

type communitySessionUnreadBody struct{ t *testing.T }

func (b communitySessionUnreadBody) Read([]byte) (int, error) {
	b.t.Fatal("session-store failure read body")
	return 0, io.EOF
}
func TestCommunitySessionStoreFailurePreservesExistingContract(t *testing.T) {
	service := &communityRouteModeration{}
	sessions := &communityRouteSessions{err: errors.New("synthetic session-store outage")}
	router := NewRouterWithMetrics(nil, nil, middleware.NewAuthMiddleware(sessions), zap.NewNop(), nil)
	if err := router.RegisterCommunityModerationRoutes(review.NewModerationHandler(service)); err != nil {
		t.Fatal(err)
	}
	for _, scenario := range []string{"outage", "canceled lookup"} {
		ctx, cancel := context.WithCancel(context.Background())
		sessions.cancel = nil
		sessions.err = errors.New("synthetic session-store outage")
		if scenario == "canceled lookup" {
			sessions.cancel = cancel
			sessions.err = context.Canceled
		}
		for _, suffix := range []string{"/claim", "/decisions"} {
			req := httptest.NewRequest("POST", "/api/v1/content-reviews/"+communityRouteReview+suffix, communitySessionUnreadBody{t}).WithContext(ctx)
			req.Header.Set("X-User-ID", communityRouteStaff)
			req.Header.Set("X-Role", "moderator")
			req.Header.Set("X-Token-Iat", "100")
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)
			if w.Code != 500 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), `"code":50004`) || strings.Contains(w.Body.String(), "synthetic") {
				t.Fatal(w.Code, w.Header(), w.Body)
			}
		}
		cancel()
	}
	if service.calls != 0 {
		t.Fatal("session outage reached business operation")
	}
}
