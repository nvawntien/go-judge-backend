package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/middleware"
	problemhttp "go-judge-system/services/problem/internal/adapter/inbound/http"
	quizhttp "go-judge-system/services/problem/internal/adapter/inbound/http/handler/quiz"
	application "go-judge-system/services/problem/internal/application/usecase/quiz"
	"go.uber.org/zap"
)

type quizHTTPTestSessions struct{}

func (quizHTTPTestSessions) GetLogoutAllIAT(context.Context, string) (int64, error) { return 0, nil }
func (quizHTTPTestSessions) SetLogoutAllIAT(context.Context, string, int64) error   { return nil }

// Automated synthetic publication fixture ONLY. Production approval stays
// unavailable. Reuse Code8's owning fixture/adapter unmodified; never seed a
// production quiz or claim a real contributor/moderator demo from this test.
func TestQuizHTTPCompositionPostgres(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	f := publishQuizEvaluationFixture(t, db, nil)
	store, err := NewQuizEvaluation(db)
	if err != nil {
		t.Fatal(err)
	}
	service := application.New(store, store, time.Now)
	router, err := problemhttp.NewRouterWithQuiz(nil, nil, middleware.NewAuthMiddleware(quizHTTPTestSessions{}), zap.NewNop(), nil, quizhttp.New(service))
	if err != nil {
		t.Fatal(err)
	}
	user, attempt := uuid.NewString(), uuid.NewString()
	send := func(method, revision, identity string, status int) *httptest.ResponseRecorder {
		t.Helper()
		path := "/api/v1/quizzes/" + f.quiz
		body := ""
		if method == "POST" {
			path += "/answers"
			body = fmt.Sprintf(`{"quiz_attempt_id":%q,"revision_id":%q,"selected_option":1}`, attempt, revision)
		}
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		// An unverified expiry/role without identity cannot authenticate a Guest.
		req.Header.Set("X-User-Premium-Until", "253402300799")
		req.Header.Set("X-Role", "admin")
		if identity != "" {
			req.Header.Set("X-User-ID", identity)
			req.Header.Set("X-Role", "user")
			req.Header.Set("X-Token-Iat", "100")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("HTTP %d %v %s", w.Code, w.Header(), w.Body)
		}
		return w
	}
	w := send("GET", "", "", 200)
	var detail struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if json.Unmarshal(w.Body.Bytes(), &detail) != nil || len(detail.Data) != 5 || detail.Data["correct_option"] != nil || detail.Data["explanation"] != nil {
		t.Fatal("private GET", w.Body)
	}
	send("POST", f.revision, "", 401)
	send("POST", uuid.NewString(), user, 409)
	if a, b, c := quizEvaluationCount(t, db, attempt); a != 0 || b != 0 || c != 0 {
		t.Fatal("failed answer wrote", a, b, c)
	}
	savedAttempt := attempt
	committed := send("POST", f.revision, user, 200).Body.String()
	if !strings.Contains(committed, "Synthetic fixture explanation") {
		t.Fatal("missing exact committed feedback", committed)
	}
	if replay := send("POST", f.revision, user, 200).Body.String(); replay != committed {
		t.Fatal("different replay", replay)
	}
	if a, b, c := quizEvaluationCount(t, db, attempt); a != 1 || b != 1 || c != 1 {
		t.Fatal("non-atomic/duplicate", a, b, c)
	}
	send("POST", f.revision, uuid.NewString(), 409)
	if _, err = db.Exec(`UPDATE public.quizzes SET is_hidden=true WHERE id=$1`, f.quiz); err != nil {
		t.Fatal(err)
	}
	send("GET", "", "", 404)
	send("POST", f.revision, user, 404)
	attempt = uuid.NewString()
	hiddenAttempt := attempt
	send("POST", f.revision, user, 404)
	if _, err = db.Exec(`UPDATE public.quizzes SET is_hidden=false,deleted_at=clock_timestamp() WHERE id=$1`, f.quiz); err != nil {
		t.Fatal(err)
	}
	send("GET", "", "", 404)
	attempt = savedAttempt
	send("POST", f.revision, user, 404)
	if a, b, c := quizEvaluationCount(t, db, hiddenAttempt); a != 0 || b != 0 || c != 0 {
		t.Fatal("hidden/deleted attempt wrote", a, b, c)
	}
}
