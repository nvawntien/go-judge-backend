package http

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/middleware"
	"go-judge-system/pkg/rbac"
	quizhttp "go-judge-system/services/problem/internal/adapter/inbound/http/handler/quiz"
	application "go-judge-system/services/problem/internal/application/usecase/quiz"
	"go.uber.org/zap"
)

const routeQuiz = "a1000000-0000-4000-8000-000000000001"
const routeRevision = "a1000000-0000-4000-8000-000000000002"
const routeAttempt = "a1000000-0000-4000-8000-000000000003"
const routeUser = "a1000000-0000-4000-8000-000000000004"

type quizRouteService struct {
	reads, answers int
	actor          application.Actor
}

func (s *quizRouteService) Read(_ context.Context, a application.Actor, id string) (application.Detail, error) {
	s.reads++
	s.actor = a
	return application.Detail{QuizID: id, RevisionID: routeRevision, Track: contenttrack.DSA, Question: "Which?", Options: [4]string{"a", "b", "c", "d"}}, nil
}
func (s *quizRouteService) Evaluate(_ context.Context, a application.Answer) (application.Result, error) {
	s.answers++
	s.actor = a.Actor
	return application.Result{AttemptID: a.AttemptID, QuizID: a.QuizID, RevisionID: a.RevisionID, SelectedOption: a.SelectedOption, Correct: true, CorrectOption: 2, Explanation: "committed"}, nil
}

type quizCutoff struct {
	value int64
	calls int
}

func (s *quizCutoff) GetLogoutAllIAT(context.Context, string) (int64, error) {
	s.calls++
	return s.value, nil
}
func (s *quizCutoff) SetLogoutAllIAT(context.Context, string, int64) error { return nil }
func routeRequest(method string, signedIn bool) *http.Request {
	path := "/api/v1/quizzes/" + routeQuiz
	if method == "POST" {
		path += "/answers"
	}
	req := httptest.NewRequest(method, path, strings.NewReader(`{"quiz_attempt_id":"`+routeAttempt+`","revision_id":"`+routeRevision+`","selected_option":2}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-Premium-Until", strconv.FormatInt(time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC).Unix(), 10))
	if signedIn {
		req.Header.Set("X-User-ID", routeUser)
		req.Header.Set("X-Role", "user")
		req.Header.Set("X-Token-Iat", "100")
	}
	return req
}
func sendQuiz(t *testing.T, r *Router, req *http.Request, status int) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	r.engine.ServeHTTP(w, req)
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("response %d %v %s", w.Code, w.Header(), w.Body)
	}
	return w
}
func TestQuizRoutesUseExistingSessionValidation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s := &quizRouteService{}
	cutoff := &quizCutoff{}
	r, err := NewRouterWithQuiz(nil, nil, middleware.NewAuthMiddleware(cutoff), zap.NewNop(), nil, quizhttp.New(s))
	if err != nil {
		t.Fatal(err)
	}
	w := sendQuiz(t, r, routeRequest("GET", false), 200)
	if s.actor != (application.Actor{}) || cutoff.calls != 0 || strings.Contains(w.Body.String(), "correct_option") || strings.Contains(w.Body.String(), "explanation") {
		t.Fatal("guest projection/authority", w.Body, s.actor)
	}
	for _, method := range []string{"GET", "POST"} {
		w = sendQuiz(t, r, routeRequest(method, true), 200)
		if s.actor.UserID != routeUser || s.actor.Role != rbac.RoleUser || !s.actor.PremiumUntil.Equal(time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)) {
			t.Fatal("verified binding", s.actor)
		}
		if method == "POST" && !strings.Contains(w.Body.String(), "committed") {
			t.Fatal(w.Body)
		}
	}
	reads, answers := s.reads, s.answers
	for _, method := range []string{"GET", "POST"} {
		cutoff.value = 100
		sendQuiz(t, r, routeRequest(method, true), 401)
		cutoff.value = 0
		bad := routeRequest(method, true)
		bad.Header.Set("X-Role", "owner")
		sendQuiz(t, r, bad, 403)
		bad = routeRequest(method, true)
		bad.Header.Del("X-Token-Iat")
		sendQuiz(t, r, bad, 401)
	}
	if s.reads != reads || s.answers != answers {
		t.Fatal("invalid identity reached business logic")
	}
}

type quizUnreadBody struct{ t *testing.T }

func (b quizUnreadBody) Read([]byte) (int, error) {
	b.t.Fatal("guest body read before auth")
	return 0, io.EOF
}
func (b quizUnreadBody) Close() error { return nil }
func TestQuizGuestAnswerRejectedBeforeParsing(t *testing.T) {
	s := &quizRouteService{}
	r, err := NewRouterWithQuiz(nil, nil, middleware.NewAuthMiddleware(&quizCutoff{}), zap.NewNop(), nil, quizhttp.New(s))
	if err != nil {
		t.Fatal(err)
	}
	req := routeRequest("POST", false)
	req.Body = quizUnreadBody{t}
	sendQuiz(t, r, req, 401)
	if s.answers != 0 {
		t.Fatal("guest answered")
	}
}
func TestQuizRoutesRemainAbsentByDefaultAndRefuseMissingDependencies(t *testing.T) {
	r := NewRouterWithMetrics(nil, nil, middleware.NewAuthMiddleware(&quizCutoff{}), zap.NewNop(), nil)
	w := httptest.NewRecorder()
	r.engine.ServeHTTP(w, routeRequest("GET", false))
	if w.Code != 404 {
		t.Fatal("default activated Quiz")
	}
	if r.RegisterQuizRoutes(nil) == nil {
		t.Fatal("nil handler registered")
	}
	if _, err := NewRouterWithQuiz(nil, nil, nil, zap.NewNop(), nil, quizhttp.New(&quizRouteService{})); err == nil {
		t.Fatal("nil authentication registered")
	}
	if err := (*Router)(nil).RegisterQuizRoutes(quizhttp.New(&quizRouteService{})); err == nil {
		t.Fatal("nil router registered")
	}
}
