package review

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type moderatorReadDouble struct {
	calls            int
	actor            community.Actor
	limit            int
	cursor, reviewID string
	err              error
	cancel           context.CancelFunc
	queue            community.ModeratorQueue
	detail           community.ModeratorDetail
}

func (s *moderatorReadDouble) Queue(_ context.Context, actor community.Actor, limit int, cursor string) (community.ModeratorQueue, error) {
	s.calls++
	s.actor, s.limit, s.cursor = actor, limit, cursor
	if s.cancel != nil {
		s.cancel()
	}
	return s.queue, s.err
}
func (s *moderatorReadDouble) Detail(_ context.Context, actor community.Actor, id string) (community.ModeratorDetail, error) {
	s.calls++
	s.actor, s.reviewID = actor, id
	if s.cancel != nil {
		s.cancel()
	}
	return s.detail, s.err
}

func serveModeratorRead(service ModeratorReadService, claims *auth.Claims, detail bool, req *http.Request) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if claims != nil {
		r.Use(func(c *gin.Context) { auth.SetClaims(c, *claims); c.Next() })
	}
	h := NewModeratorReadHandler(service)
	if detail {
		r.GET("/reviews/:review_id", h.Detail)
	} else {
		r.GET("/reviews", h.Queue)
	}
	// Headers cannot replace typed verified claims in these adapters.
	req.Header.Set("X-User-ID", staffHTTPID)
	req.Header.Set("X-Role", "admin")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func readPath(detail bool) string {
	if detail {
		return "/reviews/" + reviewHTTPID
	}
	return "/reviews"
}

func checkModeratorRead(t *testing.T, w *httptest.ResponseRecorder, status int) map[string]json.RawMessage {
	t.Helper()
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("response %d %v %s", w.Code, w.Header(), w.Body)
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	codes := map[int]string{200: "20003", 400: "40001", 401: "40100", 403: "40300", 404: "40400", 409: "40900", 503: "50300"}
	if string(envelope["code"]) != codes[status] {
		t.Fatal("wrong code", w.Body)
	}
	if status != 200 {
		if envelope["data"] != nil {
			t.Fatal("error contains data", w.Body)
		}
		for _, private := range []string{"PRIVATE", "correct_option", "explanation", "driver"} {
			if strings.Contains(w.Body.String(), private) {
				t.Fatal("private error", w.Body)
			}
		}
	}
	return envelope
}

func TestModeratorReadHTTPVerifiedActorAndExactDTO(t *testing.T) {
	summary := community.ModeratorReviewSummary{ReviewID: reviewHTTPID, ContentID: commandHTTPID, RevisionID: decisionHTTPID, QuizID: staffHTTPID, Kind: reviewlifecycle.Quiz, State: reviewlifecycle.Claimed, ClaimStatus: "mine", CanDecide: true}
	cursor := "next"
	s := &moderatorReadDouble{
		queue:  community.ModeratorQueue{Items: []community.ModeratorReviewSummary{summary}, NextCursor: &cursor},
		detail: community.ModeratorDetail{Review: summary, Quiz: &community.ModeratorQuiz{Question: "PRIVATE question", Options: [4]string{"a", "b", "c", "d"}, CorrectOption: 2, Explanation: "PRIVATE explanation"}},
	}
	for _, role := range []rbac.Role{rbac.RoleModerator, rbac.RoleAdmin} {
		cl := staffClaims()
		cl.Role = role
		for _, detail := range []bool{false, true} {
			envelope := checkModeratorRead(t, serveModeratorRead(s, cl, detail, httptest.NewRequest("GET", readPath(detail), nil)), 200)
			var expected any = s.queue
			if detail {
				expected = s.detail
				if s.reviewID != reviewHTTPID {
					t.Fatal(s.reviewID)
				}
			} else {
				if s.limit != 20 || s.cursor != "" {
					t.Fatal(s.limit, s.cursor)
				}
				if strings.Contains(string(envelope["data"]), "PRIVATE") || strings.Contains(string(envelope["data"]), "correct_option") {
					t.Fatal("queue leaked Quiz payload")
				}
			}
			raw, err := json.Marshal(expected)
			if err != nil {
				t.Fatal(err)
			}
			if string(raw) != string(envelope["data"]) {
				t.Fatalf("DTO changed: %s != %s", raw, envelope["data"])
			}
			if s.actor.ID != cl.UserID || s.actor.Role != cl.Role || !s.actor.PremiumUntil.Equal(cl.PremiumUntil) {
				t.Fatal("actor changed", s.actor)
			}
		}
	}
}

func TestModeratorReadHTTPAuthorizesBeforeQueryAndBody(t *testing.T) {
	for _, cl := range []*auth.Claims{nil, {}, {UserID: staffHTTPID, Role: rbac.RoleUser}, {UserID: staffHTTPID, Role: "owner"}, {UserID: strings.ToUpper(staffHTTPID), Role: rbac.RoleAdmin}} {
		status := 401
		if cl != nil && cl.Role == rbac.RoleUser {
			status = 403
		}
		for _, detail := range []bool{false, true} {
			s := &moderatorReadDouble{}
			req := httptest.NewRequest("GET", readPath(detail), moderationUnreadBody{t})
			req.URL.RawQuery = "limit=%zz&actor_id=PRIVATE"
			checkModeratorRead(t, serveModeratorRead(s, cl, detail, req), status)
			if s.calls != 0 {
				t.Fatal("unauthorized invocation")
			}
		}
	}
}

func TestModeratorReadHTTPStrictQueriesAndUUID(t *testing.T) {
	invalid := []string{"limit=", "limit=0", "limit=101", "limit=-1", "limit=01", "limit=%2B1", "limit=1.0", "limit=1e1", "limit=+1", "limit=99999999999999999999999", "limit=1&limit=2", "cursor=", "cursor", "cursor=x&cursor=x", "limit=1&%6cimit=2", "cursor=" + strings.Repeat("x", 129), "actor_id=PRIVATE", "content_kind=quiz", "unknown", "limit=20;cursor=x", "cursor=%zz", "%zz=x"}
	for _, query := range invalid {
		t.Run(query, func(t *testing.T) {
			s := &moderatorReadDouble{}
			req := httptest.NewRequest("GET", "/reviews", moderationUnreadBody{t})
			req.URL.RawQuery = query
			checkModeratorRead(t, serveModeratorRead(s, staffClaims(), false, req), 400)
			if s.calls != 0 {
				t.Fatal("invalid query invoked service")
			}
		})
	}
	for _, query := range []string{"limit=1", "cursor=", "unknown=x", "limit=%zz"} {
		s := &moderatorReadDouble{}
		req := httptest.NewRequest("GET", readPath(true), moderationUnreadBody{t})
		req.URL.RawQuery = query
		checkModeratorRead(t, serveModeratorRead(s, staffClaims(), true, req), 400)
		if s.calls != 0 {
			t.Fatal("detail query invoked service")
		}
	}
	for _, id := range []string{"1", strings.ToUpper(reviewHTTPID), "00000000-0000-0000-0000-000000000000", strings.ReplaceAll(reviewHTTPID, "-", "")} {
		s := &moderatorReadDouble{}
		checkModeratorRead(t, serveModeratorRead(s, staffClaims(), true, httptest.NewRequest("GET", "/reviews/"+id, moderationUnreadBody{t})), 400)
		if s.calls != 0 {
			t.Fatal("invalid ID invoked service")
		}
	}
	for _, tc := range []struct {
		query  string
		limit  int
		cursor string
	}{{"limit=1", 1, ""}, {"limit=100&cursor=a%2Db_", 100, "a-b_"}, {"cursor=" + strings.Repeat("x", 128), 20, strings.Repeat("x", 128)}} {
		s := &moderatorReadDouble{}
		checkModeratorRead(t, serveModeratorRead(s, staffClaims(), false, httptest.NewRequest("GET", "/reviews?"+tc.query, nil)), 200)
		if s.limit != tc.limit || s.cursor != tc.cursor {
			t.Fatal("query changed", s.limit, s.cursor)
		}
	}
}

type moderatorProbeBody struct {
	t      *testing.T
	reads  int
	cancel context.CancelFunc
	err    error
}

func (b *moderatorProbeBody) Read(p []byte) (int, error) {
	b.reads++
	if len(p) != 1 || b.reads != 1 {
		b.t.Fatal("body read exceeded one byte")
	}
	if b.cancel != nil {
		b.cancel()
	}
	if b.err != nil {
		return 0, b.err
	}
	p[0] = 'x'
	return 1, nil
}

func TestModeratorReadHTTPRejectsBodiesIncludingChunked(t *testing.T) {
	for _, detail := range []bool{false, true} {
		for _, length := range []int64{-1, 0, 1, 1000000} {
			body := &moderatorProbeBody{t: t}
			req := httptest.NewRequest("GET", readPath(detail), body)
			req.ContentLength = length
			if length == -1 {
				req.TransferEncoding = []string{"chunked"}
			}
			s := &moderatorReadDouble{}
			checkModeratorRead(t, serveModeratorRead(s, staffClaims(), detail, req), 400)
			if body.reads != 1 || s.calls != 0 {
				t.Fatal(body.reads, s.calls)
			}
		}
		// A declared body truncated before its first byte is still forbidden.
		req := httptest.NewRequest("GET", readPath(detail), strings.NewReader(""))
		req.ContentLength = 1
		checkModeratorRead(t, serveModeratorRead(&moderatorReadDouble{}, staffClaims(), detail, req), 400)
	}
}

func TestModeratorReadHTTPErrorsCancellationAndMissingService(t *testing.T) {
	for _, detail := range []bool{false, true} {
		for _, tc := range []struct {
			err    error
			status int
		}{{domain.ErrActorUnauthenticated, 401}, {domain.ErrPermissionDenied, 403}, {domain.ErrProblemNotFound, 404}, {reviewlifecycle.ErrInvalid, 400}, {reviewlifecycle.ErrConflict, 409}, {reviewlifecycle.ErrUnavailable, 503}, {context.Canceled, 503}, {errors.New("PRIVATE driver correct_option explanation"), 503}} {
			s := &moderatorReadDouble{err: tc.err, detail: community.ModeratorDetail{Quiz: &community.ModeratorQuiz{Explanation: "PRIVATE"}}}
			checkModeratorRead(t, serveModeratorRead(s, staffClaims(), detail, httptest.NewRequest("GET", readPath(detail), nil)), tc.status)
		}
		checkModeratorRead(t, serveModeratorRead(nil, staffClaims(), detail, httptest.NewRequest("GET", readPath(detail), nil)), 503)
		for _, phase := range []string{"entry", "body", "service"} {
			ctx, cancel := context.WithCancel(context.Background())
			s := &moderatorReadDouble{detail: community.ModeratorDetail{Quiz: &community.ModeratorQuiz{Explanation: "PRIVATE"}}}
			var body io.Reader = moderationUnreadBody{t}
			if phase == "entry" {
				cancel()
			}
			if phase == "body" {
				body = &moderatorProbeBody{t: t, cancel: cancel, err: context.Canceled}
			}
			if phase == "service" {
				body = nil
				s.cancel = cancel
			}
			req := httptest.NewRequest("GET", readPath(detail), body).WithContext(ctx)
			checkModeratorRead(t, serveModeratorRead(s, staffClaims(), detail, req), 503)
			if phase != "service" && s.calls != 0 {
				t.Fatal("canceled request invoked service")
			}
			cancel()
		}
		body := &moderatorProbeBody{t: t, err: errors.New("PRIVATE driver read failure")}
		checkModeratorRead(t, serveModeratorRead(&moderatorReadDouble{}, staffClaims(), detail, httptest.NewRequest("GET", readPath(detail), body)), 503)
	}
}

type moderatorCursorStore struct{ calls int }

func (s *moderatorCursorStore) Queue(context.Context, *community.ReviewCursor, int) ([]community.ModeratorRecord, error) {
	s.calls++
	return nil, nil
}
func (s *moderatorCursorStore) Detail(context.Context, string) (community.ModeratorRecord, error) {
	s.calls++
	return community.ModeratorRecord{}, domain.ErrProblemNotFound
}
func TestModeratorReadHTTPApplicationRejectsInvalidCursor(t *testing.T) {
	store := &moderatorCursorStore{}
	service := community.NewModeratorReads(store)
	for _, cursor := range []string{"invalid", "====", "not_a_timestamp_or_review"} {
		checkModeratorRead(t, serveModeratorRead(service, staffClaims(), false, httptest.NewRequest("GET", "/reviews?cursor="+cursor, nil)), 400)
	}
	if store.calls != 0 {
		t.Fatal("malformed cursor reached storage")
	}
	envelope := checkModeratorRead(t, serveModeratorRead(service, staffClaims(), false, httptest.NewRequest("GET", "/reviews", nil)), 200)
	var data community.ModeratorQueue
	if err := json.Unmarshal(envelope["data"], &data); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(data.Items, []community.ModeratorReviewSummary{}) || data.NextCursor != nil {
		t.Fatal("empty queue projection changed", string(envelope["data"]))
	}
}
