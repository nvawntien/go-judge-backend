package http

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"

	"go-judge-system/pkg/middleware"
	"go-judge-system/services/problem/internal/adapter/inbound/http/handler/review"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"go.uber.org/zap"
)

type quizAuthoringRouteService struct{ calls int }

func (s *quizAuthoringRouteService) SaveDraft(context.Context, community.Actor, community.QuizDraftInput) (community.QuizDraftResult, error) {
	s.calls++
	return community.QuizDraftResult{}, reviewlifecycle.ErrUnavailable
}

func (s *quizAuthoringRouteService) SubmitReview(context.Context, community.Actor, community.QuizSubmissionInput, community.QuizPrecheckCommand) (reviewlifecycle.Outcome, error) {
	s.calls++
	return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
}

func TestQuizAuthoringRoutesRemainAbsentByDefaultAndRequireSession(t *testing.T) {
	sessions := &communityRouteSessions{}
	service := &quizAuthoringRouteService{}
	router := NewRouterWithMetrics(nil, nil, middleware.NewAuthMiddleware(sessions), zap.NewNop(), nil)
	path := "/api/v1/quizzes/" + communityRouteReview + "/draft"
	request := func(identity bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest("PUT", path, strings.NewReader(`{}`))
		if identity {
			req.Header.Set("X-User-ID", communityRouteStaff)
			req.Header.Set("X-Role", "user")
			req.Header.Set("X-Token-Iat", "100")
		}
		w := httptest.NewRecorder()
		router.engine.ServeHTTP(w, req)
		return w
	}
	if w := request(false); w.Code != 404 {
		t.Fatal("default authoring activated", w.Code)
	}
	if err := router.RegisterQuizAuthoringRoutes(review.NewQuizAuthoringHandler(service)); err != nil {
		t.Fatal(err)
	}
	if w := request(false); w.Code != 401 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("guest or cacheable denial", w.Code)
	}
	sessions.cutoff = 100
	if w := request(true); w.Code != 401 || service.calls != 0 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("retired session reached application", w.Code, service.calls)
	}
	if err := (*Router)(nil).RegisterQuizAuthoringRoutes(review.NewQuizAuthoringHandler(service)); err == nil {
		t.Fatal("nil router registered")
	}
	if err := router.RegisterQuizAuthoringRoutes(nil); err == nil {
		t.Fatal("nil handler registered")
	}
}
