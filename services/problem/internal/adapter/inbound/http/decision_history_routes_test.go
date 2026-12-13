package http

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"go-judge-system/pkg/middleware"
	"go-judge-system/services/problem/internal/adapter/inbound/http/handler/review"
	"go-judge-system/services/problem/internal/application/dto"
	"go-judge-system/services/problem/internal/domain/moderationdetail"
	"go.uber.org/zap"
)

type historyRouteReader struct{ calls int }

func (s *historyRouteReader) Get(_ context.Context, actor moderationdetail.Actor, r, d string) (dto.ModerationDetail, error) {
	s.calls++
	if actor.UserID != communityRouteStaff || r != communityRouteReview || d != communityRouteCommand {
		return dto.ModerationDetail{}, moderationdetail.ErrInvalid
	}
	return dto.ModerationDetail{ReviewID: r, DecisionID: d}, nil
}
func TestDecisionHistoryProfile(t *testing.T) {
	sessions := &communityRouteSessions{}
	router := NewRouterWithMetrics(nil, nil, middleware.NewAuthMiddleware(sessions), zap.NewNop(), nil)
	path := "/api/v1/content-reviews/" + communityRouteReview + "/decisions/" + communityRouteCommand
	initial := httptest.NewRecorder()
	router.engine.ServeHTTP(initial, httptest.NewRequest("GET", path, nil))
	if initial.Code != 404 {
		t.Fatal("default exposed history")
	}
	service := &historyRouteReader{}
	if err := router.RegisterDecisionHistoryRoute(review.NewGetModerationDecisionHandler(service)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, query, body string
		auth              bool
		cutoff            int64
		status            int
	}{
		{"guest", "", "", false, 0, 401}, {"revoked", "", "", true, 100, 401},
		{"override", "?recipient=other", "", true, 0, 400}, {"duplicate", "?id=x&id=y", "", true, 0, 400},
		{"malformed", "?id=%zz", "", true, 0, 400}, {"body", "", "{}", true, 0, 400}, {"owner", "", "", true, 0, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sessions.cutoff = tc.cutoff
			req := httptest.NewRequest("GET", path+tc.query, strings.NewReader(tc.body))
			if tc.auth {
				req.Header.Set("X-User-ID", communityRouteStaff)
				req.Header.Set("X-Role", "user")
				req.Header.Set("X-Token-Iat", "100")
			}
			w := httptest.NewRecorder()
			router.engine.ServeHTTP(w, req)
			if w.Code != tc.status || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal(w.Code, w.Header())
			}
		})
	}
	if service.calls != 1 {
		t.Fatal("unauthorized or malformed request reached use case")
	}
}
