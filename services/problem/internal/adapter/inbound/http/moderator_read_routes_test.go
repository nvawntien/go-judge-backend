package http

import (
	"context"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"go-judge-system/pkg/middleware"
	"go-judge-system/services/problem/internal/adapter/inbound/http/handler/review"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go.uber.org/zap"
)

type moderatorRouteReads struct{ calls int }

func (s *moderatorRouteReads) Queue(context.Context, community.Actor, int, string) (community.ModeratorQueue, error) {
	s.calls++
	return community.ModeratorQueue{Items: []community.ModeratorReviewSummary{}}, nil
}
func (s *moderatorRouteReads) Detail(context.Context, community.Actor, string) (community.ModeratorDetail, error) {
	s.calls++
	return community.ModeratorDetail{Quiz: &community.ModeratorQuiz{Explanation: "PRIVATE"}}, nil
}

func TestModeratorReadRoutesOptInSessionAuthAndNoStore(t *testing.T) {
	sessions := &communityRouteSessions{}
	service := &moderatorRouteReads{}
	router := NewRouterWithMetrics(nil, nil, middleware.NewAuthMiddleware(sessions), zap.NewNop(), nil)
	paths := []string{"/api/v1/content-reviews", "/api/v1/content-reviews/" + communityRouteReview}
	for _, path := range paths {
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 404 {
			t.Fatal("default registered moderator reads")
		}
	}
	if err := router.RegisterCommunityModeratorReadRoutes(review.NewModeratorReadHandler(service)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, role    string
		authenticated bool
		cutoff        int64
		status        int
	}{
		{"guest", "", false, 0, 401}, {"user", "user", true, 0, 403}, {"unsupported", "owner", true, 0, 403}, {"revoked", "moderator", true, 100, 401}, {"moderator", "moderator", true, 0, 200}, {"admin", "admin", true, 0, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sessions.cutoff = tc.cutoff
			for _, path := range paths {
				var body io.Reader
				if tc.status != 200 {
					body = communitySessionUnreadBody{t}
					path += "?actor_id=PRIVATE&limit=%zz"
				}
				req := httptest.NewRequest("GET", path, body)
				if tc.authenticated {
					req.Header.Set("X-User-ID", communityRouteStaff)
					req.Header.Set("X-Role", tc.role)
					req.Header.Set("X-Token-Iat", "100")
				}
				w := httptest.NewRecorder()
				router.engine.ServeHTTP(w, req)
				if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" {
					t.Fatal(w.Code, w.Header(), w.Body)
				}
				if tc.status == 200 {
					if !strings.Contains(w.Body.String(), `"code":20003`) {
						t.Fatal(w.Body)
					}
				} else if strings.Contains(w.Body.String(), "PRIVATE") || strings.Contains(w.Body.String(), `"data"`) {
					t.Fatal("private denial", w.Body)
				}
			}
		})
	}
	if service.calls != 4 {
		t.Fatal("denied requests reached service", service.calls)
	}
}

func TestModeratorReadRoutesSessionStoreFailureAndCancellation(t *testing.T) {
	for _, canceled := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		sessions := &communityRouteSessions{err: errors.New("PRIVATE session driver failure")}
		if canceled {
			sessions.cancel = cancel
			sessions.err = context.Canceled
		}
		service := &moderatorRouteReads{}
		router := NewRouterWithMetrics(nil, nil, middleware.NewAuthMiddleware(sessions), zap.NewNop(), nil)
		if err := router.RegisterCommunityModeratorReadRoutes(review.NewModeratorReadHandler(service)); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{"/api/v1/content-reviews", "/api/v1/content-reviews/" + communityRouteReview} {
			req := httptest.NewRequest("GET", path, communitySessionUnreadBody{t}).WithContext(ctx)
			req.Header.Set("X-User-ID", communityRouteStaff)
			req.Header.Set("X-Role", "moderator")
			req.Header.Set("X-Token-Iat", "100")
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)
			if w.Code != 500 || w.Header().Get("Cache-Control") != "no-store" || !strings.Contains(w.Body.String(), `"code":50004`) || strings.Contains(w.Body.String(), "PRIVATE") || strings.Contains(w.Body.String(), `"data"`) {
				t.Fatal(w.Code, w.Header(), w.Body)
			}
		}
		cancel()
		if service.calls != 0 {
			t.Fatal("auth-store failure reached service")
		}
	}
}

func TestModeratorReadRoutesRefuseMissingWiring(t *testing.T) {
	h := review.NewModeratorReadHandler(&moderatorRouteReads{})
	for _, router := range []*Router{nil, {}, NewRouterWithMetrics(nil, nil, nil, zap.NewNop(), nil)} {
		if err := router.RegisterCommunityModeratorReadRoutes(h); err == nil {
			t.Fatal("missing dependency accepted")
		}
	}
	router := NewRouterWithMetrics(nil, nil, middleware.NewAuthMiddleware(&communityRouteSessions{}), zap.NewNop(), nil)
	if err := router.RegisterCommunityModeratorReadRoutes(nil); err == nil {
		t.Fatal("nil handler accepted")
	}
	if len(router.engine.Routes()) != 0 {
		t.Fatal("partial registration")
	}
}

func TestModeratorReadRoutesCoexistWithCommands(t *testing.T) {
	for _, readsFirst := range []bool{false, true} {
		router := NewRouterWithMetrics(nil, nil, middleware.NewAuthMiddleware(&communityRouteSessions{}), zap.NewNop(), nil)
		reads := review.NewModeratorReadHandler(&moderatorRouteReads{})
		commands := review.NewModerationHandler(&communityRouteModeration{})
		if readsFirst {
			if err := router.RegisterCommunityModeratorReadRoutes(reads); err != nil {
				t.Fatal(err)
			}
		}
		if err := router.RegisterCommunityModerationRoutes(commands); err != nil {
			t.Fatal(err)
		}
		if !readsFirst {
			if err := router.RegisterCommunityModeratorReadRoutes(reads); err != nil {
				t.Fatal(err)
			}
		}
		routes := router.engine.Routes()
		if len(routes) != 4 {
			t.Fatal("registrar duplicated commands", routes)
		}
		for _, path := range []string{"/api/v1/content-reviews/" + communityRouteReview + "/claim", "/api/v1/content-reviews/" + communityRouteReview + "/decisions"} {
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, httptest.NewRequest("POST", path, nil))
			if w.Code != 401 || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("command route changed", w.Code, w.Header(), w.Body)
			}
		}
	}
}
