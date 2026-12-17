package review

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

const authorQuizID = "b1000000-0000-4000-8000-000000000001"

type authoringService struct {
	calls  int
	track  string
	actor  community.Actor
	cancel context.CancelFunc
}

func (s *authoringService) SaveDraft(_ context.Context, a community.Actor, in community.QuizDraftInput) (community.QuizDraftResult, error) {
	s.calls++
	s.actor = a
	if in.Track != nil {
		s.track = string(*in.Track)
	}
	if s.cancel != nil {
		s.cancel()
	}
	return community.QuizDraftResult{QuizID: in.QuizID, RevisionID: in.RevisionID}, nil
}

func (s *authoringService) SubmitReview(_ context.Context, a community.Actor, in community.QuizSubmissionInput, _ community.QuizPrecheckCommand) (reviewlifecycle.Outcome, error) {
	s.calls++
	s.actor = a
	if s.cancel != nil {
		s.cancel()
	}
	return reviewlifecycle.Outcome{ID: in.ReviewID}, nil
}

func authoringRequest(service *authoringService, authenticated, draft bool, body io.Reader, ctx context.Context) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if authenticated {
		r.Use(func(c *gin.Context) {
			auth.SetClaims(c, auth.Claims{UserID: staffHTTPID, Role: rbac.RoleUser})
			c.Next()
		})
	}
	h := NewQuizAuthoringHandler(service)
	if draft {
		r.PUT("/quizzes/:quiz_id/draft", h.SaveDraft)
	} else {
		r.POST("/quizzes/:quiz_id/reviews", h.SubmitReview)
	}
	method, suffix := "POST", "/reviews"
	if draft {
		method, suffix = "PUT", "/draft"
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(method, "/quizzes/"+authorQuizID+suffix, body).WithContext(ctx))
	return w
}

func draftJSON() string {
	return `{"content_id":"b1000000-0000-4000-8000-000000000002","revision_id":"b1000000-0000-4000-8000-000000000003","revision_number":"1","question":"PRIVATE question","options":["A","B","C","D"],"correct_option":1,"explanation":"PRIVATE explanation"}`
}

func submitJSON() string {
	return `{"command_id":"b1000000-0000-4000-8000-000000000004","request_id":"b1000000-0000-4000-8000-000000000005","admission_id":"b1000000-0000-4000-8000-000000000006","review_id":"b1000000-0000-4000-8000-000000000007","revision_id":"b1000000-0000-4000-8000-000000000003","precheck_command_id":"b1000000-0000-4000-8000-000000000008","precheck_id":"b1000000-0000-4000-8000-000000000009","precheck_attempt_id":"b1000000-0000-4000-8000-000000000010"}`
}

func TestQuizAuthoringHTTPVerifiedUserAndReferenceOnlyResponse(t *testing.T) {
	for _, draft := range []bool{true, false} {
		body := submitJSON()
		if draft {
			body = draftJSON()
		}
		service := &authoringService{}
		w := authoringRequest(service, true, draft, strings.NewReader(body), context.Background())
		var envelope map[string]any
		if json.Unmarshal(w.Body.Bytes(), &envelope) != nil || w.Code != 200 || service.calls != 1 || service.actor.ID != staffHTTPID || service.actor.Role != rbac.RoleUser || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), "PRIVATE") {
			t.Fatal(w.Code, w.Body.String(), service.calls)
		}
		guest := authoringRequest(&authoringService{}, false, draft, nil, context.Background())
		if guest.Code != 401 || guest.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("guest accepted", guest.Code)
		}
	}
}

func TestQuizAuthoringHTTPStrictInputBeforeInvocation(t *testing.T) {
	for _, draft := range []bool{true, false} {
		body := submitJSON()
		if draft {
			body = draftJSON()
		}
		cases := []string{`null`, `[]`, `{}`, body + `{}`, strings.Replace(body, "{", `{"actor_id":"forged",`, 1), strings.Replace(body, "{", `{"track":"reserved",`, 1), strings.Replace(body, "{", `{"revision_id":"b1000000-0000-4000-8000-000000000003",`, 1), strings.Replace(body, `"revision_id":"b1000000-0000-4000-8000-000000000003"`, `"revision_id":null`, 1), strings.Repeat(" ", 128*1024) + body}
		if draft {
			cases = append(cases, strings.Replace(body, "{", `{"track":"",`, 1), strings.Replace(body, "{", `{"track":null,`, 1), strings.Replace(body, `"revision_number":"1"`, `"revision_number":1`, 1), strings.Replace(body, `"revision_number":"1"`, `"revision_number":"01"`, 1), strings.Replace(body, `"correct_option":1`, `"correct_option":1.0`, 1), strings.Replace(body, `["A","B","C","D"]`, `["A"]`, 1))
		}
		for _, malformed := range cases {
			service := &authoringService{}
			w := authoringRequest(service, true, draft, strings.NewReader(malformed), context.Background())
			if w.Code != 400 || service.calls != 0 || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("malformed command reached application: status=%d calls=%d", w.Code, service.calls)
			}
		}
	}
}

func TestQuizAuthoringHTTPCanceledSuccessIsUncertain(t *testing.T) {
	for _, draft := range []bool{true, false} {
		ctx, cancel := context.WithCancel(context.Background())
		service := &authoringService{cancel: cancel}
		body := submitJSON()
		if draft {
			body = draftJSON()
		}
		w := authoringRequest(service, true, draft, strings.NewReader(body), ctx)
		cancel()
		if w.Code != 503 || strings.Contains(w.Body.String(), `"data"`) {
			t.Fatal("canceled command returned success", w.Code, w.Body.String())
		}
	}
}

type unreadAuthoringBody struct{ t *testing.T }

func (b unreadAuthoringBody) Read([]byte) (int, error) {
	b.t.Fatal("unauthenticated request body read")
	return 0, io.EOF
}

func TestQuizAuthoringHeadersNeverEstablishIdentity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service := &authoringService{}
	handler := NewQuizAuthoringHandler(service)
	router := gin.New()
	router.PUT("/quizzes/:quiz_id/draft", handler.SaveDraft)
	router.POST("/quizzes/:quiz_id/reviews", handler.SubmitReview)
	for _, op := range []struct{ method, suffix string }{{"PUT", "/draft"}, {"POST", "/reviews"}} {
		req := httptest.NewRequest(op.method, "/quizzes/"+authorQuizID+op.suffix, unreadAuthoringBody{t})
		req.Header.Set("X-User-ID", staffHTTPID)
		req.Header.Set("X-Role", "admin")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != 401 || service.calls != 0 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("forged identity accepted", w.Code)
		}
	}
}

func TestQuizTrackBelongsOnlyToDraft(t *testing.T) {
	for _, draft := range []bool{false, true} {
		body := submitJSON()
		if draft {
			body = draftJSON()
		}
		body = strings.Replace(body, "{", `{"track":"beyond-leetcode",`, 1)
		s := &authoringService{}
		w := authoringRequest(s, true, draft, strings.NewReader(body), t.Context())
		if draft {
			if w.Code != 200 || s.calls != 1 || s.track != "beyond-leetcode" || !s.actor.PremiumUntil.IsZero() {
				t.Fatal("classification lost or injected entitlement")
			}
		} else if w.Code != 400 || s.calls != 0 {
			t.Fatal("submission overrode track")
		}
	}
}
