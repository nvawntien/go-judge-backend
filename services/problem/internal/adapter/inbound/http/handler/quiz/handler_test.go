package quiz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	application "go-judge-system/services/problem/internal/application/usecase/quiz"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

const (
	quizID     = "ab000000-0000-4000-8000-000000000001"
	revisionID = "ab000000-0000-4000-8000-000000000002"
	attemptID  = "ab000000-0000-4000-8000-000000000003"
	userID     = "ab000000-0000-4000-8000-000000000004"
	otherID    = "ab000000-0000-4000-8000-000000000005"
	contentID  = "ab000000-0000-4000-8000-000000000006"
)

func body() string {
	return fmt.Sprintf(`{"quiz_attempt_id":%q,"revision_id":%q,"selected_option":2}`, attemptID, revisionID)
}
func claims() *auth.Claims { return &auth.Claims{UserID: userID, Role: rbac.RoleUser} }

type serviceDouble struct {
	read     func(context.Context, application.Actor, string) (application.Detail, error)
	evaluate func(context.Context, application.Answer) (application.Result, error)
}

func (s serviceDouble) Read(ctx context.Context, a application.Actor, id string) (application.Detail, error) {
	return s.read(ctx, a, id)
}
func (s serviceDouble) Evaluate(ctx context.Context, a application.Answer) (application.Result, error) {
	return s.evaluate(ctx, a)
}

// Only the test router installs claims; production registration is out of scope.
func serve(s Service, cl *auth.Claims, req *http.Request) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if cl != nil {
		r.Use(func(c *gin.Context) { auth.SetClaims(c, *cl); c.Next() })
	}
	h := New(s)
	r.GET("/quizzes/:quiz_id", h.Detail)
	r.POST("/quizzes/:quiz_id/answers", h.Answer)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}
func request(method, raw string) *http.Request {
	path := "/quizzes/" + quizID
	if method == "POST" {
		path += "/answers"
	}
	r := httptest.NewRequest(method, path, strings.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-User-ID", otherID)
	r.Header.Set("X-User-Role", "admin")
	r.Header.Set("X-User-Premium-Until", "2099-01-01T00:00:00Z")
	r.Header.Set("Cookie", "access_token=unverified")
	return r
}
func check(t *testing.T, w *httptest.ResponseRecorder, status, code int) map[string]json.RawMessage {
	t.Helper()
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("status/cache: %d %v %s", w.Code, w.Header(), w.Body)
	}
	var e map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil {
		t.Fatal(err)
	}
	if string(e["code"]) != fmt.Sprint(code) {
		t.Fatalf("code: %s", w.Body)
	}
	expected := `"success"`
	if status != 200 {
		expected = `"error"`
		if _, ok := e["data"]; ok {
			t.Fatalf("error data: %s", w.Body)
		}
	}
	if string(e["status"]) != expected {
		t.Fatalf("envelope: %s", w.Body)
	}
	return e
}
func TestVerifiedClaimsAndGuestProjection(t *testing.T) {
	for _, cl := range []*auth.Claims{nil, claims(), {UserID: userID, Role: rbac.RoleModerator}, {UserID: userID, Role: rbac.RoleAdmin}, {UserID: userID, Role: rbac.RoleUser, PremiumUntil: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)}} {
		s := serviceDouble{read: func(_ context.Context, a application.Actor, id string) (application.Detail, error) {
			want := application.Actor{}
			if cl != nil {
				want.UserID, want.Role, want.PremiumUntil = cl.UserID, cl.Role, cl.PremiumUntil
			}
			if a != want || id != quizID {
				t.Fatalf("actor/id: %+v %s", a, id)
			}
			return application.Detail{QuizID: id, RevisionID: revisionID, Track: contenttrack.DSA, Question: "question", Options: [4]string{"a", "b", "c", "d"}}, nil
		}, evaluate: func(_ context.Context, a application.Answer) (application.Result, error) {
			if a.Actor.UserID != cl.UserID || a.Actor.Role != cl.Role || !a.Actor.PremiumUntil.Equal(cl.PremiumUntil) || a.QuizID != quizID || a.AttemptID != attemptID || a.RevisionID != revisionID || a.SelectedOption != 2 {
				t.Fatalf("answer: %+v", a)
			}
			return application.Result{AttemptID: a.AttemptID, QuizID: a.QuizID, RevisionID: a.RevisionID, SelectedOption: 2, Correct: false, CorrectOption: 3, Explanation: "committed feedback"}, nil
		}}
		w := serve(s, cl, request("GET", ""))
		e := check(t, w, 200, 20003)
		var data map[string]json.RawMessage
		_ = json.Unmarshal(e["data"], &data)
		if len(data) != 5 || data["correct_option"] != nil || data["explanation"] != nil || data["options"] == nil {
			t.Fatalf("detail projection: %s", w.Body)
		}
		if cl != nil {
			w = serve(s, cl, request("POST", body()))
			e = check(t, w, 200, 20000)
			data = nil
			_ = json.Unmarshal(e["data"], &data)
			if len(data) != 7 || string(data["correct"]) != "false" || string(data["correct_option"]) != "3" || string(data["explanation"]) != `"committed feedback"` {
				t.Fatalf("answer projection: %s", w.Body)
			}
		}
	}
}

type unreadBody struct{ t *testing.T }

func (b unreadBody) Read([]byte) (int, error) {
	b.t.Fatal("unauthenticated body read")
	return 0, io.EOF
}
func (b unreadBody) Close() error { return nil }
func TestAuthenticationBeforeParsingAndSpoofing(t *testing.T) {
	for _, cl := range []*auth.Claims{nil, {}, {UserID: userID, Role: "owner"}, {UserID: strings.ToUpper(userID), Role: rbac.RoleUser}, {UserID: "00000000-0000-0000-0000-000000000000", Role: rbac.RoleUser}} {
		r := request("POST", "malformed")
		r.Body = unreadBody{t}
		check(t, serve(serviceDouble{}, cl, r), 401, 40100)
		if cl != nil {
			check(t, serve(serviceDouble{}, cl, request("GET", "")), 401, 40100)
		}
	}
}
func TestStrictAnswerBodyBeforeApplication(t *testing.T) {
	bad := map[string]string{"empty": "", "null": "null", "array": "[]", "scalar": "true", "string": `"body"`, "missing": "{}",
		"duplicate":          strings.Replace(body(), `"selected_option":2`, `"selected_option":1,"selected_option":2`, 1),
		"escaped duplicate":  strings.Replace(body(), `"selected_option":2`, `"selected_option":1,"selected_\u006fption":2`, 1),
		"duplicate revision": strings.Replace(body(), `"revision_id":`, fmt.Sprintf(`"revision_id":%q,"revision_id":`, revisionID), 1),
		"trailing":           body() + " {}", "trailing null": body() + " null", "trailing junk": body() + "!", "truncated": body()[:len(body())-1], "oversized": body() + strings.Repeat(" ", 1025)}
	for _, key := range []string{"question", "key", "explanation", "actor", "correct", "user_id", "role", "premium_until"} {
		bad["unknown "+key] = strings.TrimSuffix(body(), "}") + fmt.Sprintf(`,%q:"spoof"}`, key)
	}
	for _, value := range []string{"null", "1.0", "2e0", "0", "5", "-1", "true", `"2"`, "[]", "{}", "999999999999999999999999999999"} {
		bad["option "+value] = strings.Replace(body(), `"selected_option":2`, `"selected_option":`+value, 1)
	}
	for _, field := range []string{"quiz_attempt_id", "revision_id"} {
		original := attemptID
		if field == "revision_id" {
			original = revisionID
		}
		for _, value := range []string{`null`, `2`, `{}`, `""`, `"00000000-0000-0000-0000-000000000000"`, fmt.Sprintf("%q", strings.ToUpper(original)), fmt.Sprintf("%q", strings.ReplaceAll(original, "-", ""))} {
			bad[field+value] = strings.Replace(body(), fmt.Sprintf("%q", original), value, 1)
		}
	}
	for name, raw := range bad {
		t.Run(name, func(t *testing.T) { check(t, serve(serviceDouble{}, claims(), request("POST", raw)), 400, 40001) })
	}
	for _, method := range []string{"GET", "POST"} {
		for _, id := range []string{"invalid", strings.ToUpper(quizID), "00000000-0000-0000-0000-000000000000"} {
			r := request(method, body())
			r.URL.Path = strings.Replace(r.URL.Path, quizID, id, 1)
			check(t, serve(serviceDouble{}, claims(), r), 400, 40001)
		}
	}
}
func TestAnswerSizeBoundaryAndIntegerRange(t *testing.T) {
	for n := 1; n <= 4; n++ {
		called := false
		s := serviceDouble{evaluate: func(_ context.Context, a application.Answer) (application.Result, error) {
			called = true
			if a.SelectedOption != n {
				t.Fatal(a)
			}
			return application.Result{}, nil
		}}
		raw := strings.Replace(body(), `"selected_option":2`, fmt.Sprintf(`"selected_option":%d`, n), 1)
		raw += strings.Repeat(" ", 1024-len(raw))
		check(t, serve(s, claims(), request("POST", raw)), 200, 20000)
		if !called {
			t.Fatal("not called")
		}
		check(t, serve(serviceDouble{}, claims(), request("POST", raw+" ")), 400, 40001)
	}
}
func TestSanitizedErrorMappingAndNoFeedback(t *testing.T) {
	cases := []struct {
		err          error
		status, code int
		msg          string
	}{
		{application.ErrInvalid, 400, 40001, "invalid quiz request"}, {application.ErrUnauthenticated, 401, 40100, "quiz authentication required"}, {application.ErrNotFound, 404, 40400, "quiz not found"}, {application.ErrConflict, 409, 40900, "quiz attempt conflict"}, {application.ErrUnavailable, 503, 50300, "quiz unavailable"}, {errors.New("secret database credential and answer"), 503, 50300, "quiz unavailable"}}
	for _, tc := range cases {
		for _, method := range []string{"GET", "POST"} {
			err := fmt.Errorf("secret adapter detail: %w", tc.err)
			s := serviceDouble{read: func(context.Context, application.Actor, string) (application.Detail, error) {
				return application.Detail{Question: "PRIVATE"}, err
			}, evaluate: func(context.Context, application.Answer) (application.Result, error) {
				return application.Result{CorrectOption: 4, Explanation: "PRIVATE"}, err
			}}
			w := serve(s, claims(), request(method, body()))
			e := check(t, w, tc.status, tc.code)
			if string(e["msg"]) != fmt.Sprintf("%q", tc.msg) || strings.Contains(w.Body.String(), "PRIVATE") || strings.Contains(w.Body.String(), "secret") {
				t.Fatalf("privacy: %s", w.Body)
			}
		}
	}
	for _, method := range []string{"GET", "POST"} {
		check(t, serve(nil, claims(), request(method, body())), 503, 50300)
	}
}
func TestCanceledResultsNeverDiscloseFeedback(t *testing.T) {
	for _, method := range []string{"GET", "POST"} {
		for _, before := range []bool{true, false} {
			ctx, cancel := context.WithCancel(context.Background())
			called := false
			s := serviceDouble{read: func(context.Context, application.Actor, string) (application.Detail, error) {
				called = true
				cancel()
				return application.Detail{Question: "PRIVATE"}, nil
			}, evaluate: func(context.Context, application.Answer) (application.Result, error) {
				called = true
				cancel()
				return application.Result{CorrectOption: 4, Explanation: "PRIVATE"}, nil
			}}
			if before {
				cancel()
			}
			w := serve(s, claims(), request(method, body()).WithContext(ctx))
			check(t, w, 503, 50300)
			if called == before || strings.Contains(w.Body.String(), "PRIVATE") {
				t.Fatalf("cancellation: called=%v before=%v body=%s", called, before, w.Body)
			}
			cancel()
		}
	}
}

// Sequential protocol doubles exercise the real application binding. They are
// not owning SQL, durability, concurrency or Outbox acceptance evidence.
type readerDouble struct{ snapshot application.Snapshot }

func (r *readerDouble) Current(context.Context, string) (application.Snapshot, error) {
	return r.snapshot, nil
}

type attemptDouble struct {
	snapshot application.Snapshot
	receipt  application.Receipt
	inserts  int
}

func (a *attemptDouble) WithQuiz(_ context.Context, _ string, fn func(application.AttemptTx) error) error {
	return fn(a)
}
func (a *attemptDouble) Current(context.Context) (application.Snapshot, error) {
	return a.snapshot, nil
}
func (a *attemptDouble) FindAttempt(context.Context, string) (application.Receipt, bool, error) {
	return a.receipt, a.inserts > 0, nil
}
func (a *attemptDouble) Revision(context.Context, string) (reviewlifecycle.QuizRevision, error) {
	return a.snapshot.Revision, nil
}
func (a *attemptDouble) InsertAttemptAndEnqueue(_ context.Context, r application.Receipt) error {
	a.receipt = r
	a.inserts++
	return nil
}
func TestRealServiceActorBindingAndContainment(t *testing.T) {
	rev, err := reviewlifecycle.NewQuizRevision(revisionID, contentID, 1, "dsa", "Which?", []string{"a", "b", "c", "d"}, 2, "PRIVATE FEEDBACK")
	if err != nil {
		t.Fatal(err)
	}
	snapshot := application.Snapshot{QuizID: quizID, ContentID: contentID, Published: true, Track: contenttrack.DSA, Revision: rev}
	reader := &readerDouble{snapshot}
	attempts := &attemptDouble{snapshot: snapshot}
	s := application.New(reader, attempts, func() time.Time { return time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC) })
	w := serve(s, nil, request("GET", ""))
	check(t, w, 200, 20003)
	if strings.Contains(w.Body.String(), "PRIVATE") {
		t.Fatal(w.Body)
	}
	for i := 0; i < 2; i++ {
		w = serve(s, claims(), request("POST", body()))
		check(t, w, 200, 20000)
		if !strings.Contains(w.Body.String(), "PRIVATE FEEDBACK") {
			t.Fatal(w.Body)
		}
	}
	if attempts.inserts != 1 || attempts.receipt.UserID != userID {
		t.Fatalf("binding: %+v", attempts)
	}
	check(t, serve(s, &auth.Claims{UserID: otherID, Role: rbac.RoleUser}, request("POST", body())), 409, 40900)
	if attempts.inserts != 1 {
		t.Fatal("conflicting actor persisted")
	}
	for _, track := range []contenttrack.Track{contenttrack.BeyondLeetcode, contenttrack.Track("system-design")} {
		reader.snapshot.Track = track
		attempts.snapshot.Track = track
		for _, cl := range []*auth.Claims{nil, claims(), {UserID: userID, Role: rbac.RoleAdmin}, {UserID: userID, Role: rbac.RoleUser, PremiumUntil: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)}} {
			check(t, serve(s, cl, request("GET", "")), 404, 40400)
			if cl != nil {
				check(t, serve(s, cl, request("POST", body())), 404, 40400)
			}
		}
	}
}
