package review

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

const reviewHTTPID = "ac000000-0000-4000-8000-000000000001"
const commandHTTPID = "ac000000-0000-4000-8000-000000000002"
const decisionHTTPID = "ac000000-0000-4000-8000-000000000003"
const staffHTTPID = "ac000000-0000-4000-8000-000000000004"

func staffClaims() *auth.Claims {
	return &auth.Claims{UserID: staffHTTPID, Role: rbac.RoleModerator, PremiumUntil: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC)}
}
func decisionBody() string {
	return fmt.Sprintf(`{"command_id":%q,"decision_id":%q,"decision":"rejected","reason_category":"quality","reason":"PRIVATE REASON","comment":"PRIVATE COMMENT"}`, commandHTTPID, decisionHTTPID)
}

type moderationServiceDouble struct {
	calls  int
	claim  func(context.Context, community.Actor, string, string) (reviewlifecycle.Outcome, error)
	decide func(context.Context, community.Actor, string, string, reviewlifecycle.Decision) (reviewlifecycle.Outcome, error)
}

func (s *moderationServiceDouble) Claim(ctx context.Context, a community.Actor, c, r string) (reviewlifecycle.Outcome, error) {
	s.calls++
	return s.claim(ctx, a, c, r)
}
func (s *moderationServiceDouble) Decide(ctx context.Context, a community.Actor, c, r string, d reviewlifecycle.Decision) (reviewlifecycle.Outcome, error) {
	s.calls++
	return s.decide(ctx, a, c, r, d)
}
func serveModeration(service ModerationService, claims *auth.Claims, decision bool, body io.Reader, ctx context.Context) *httptest.ResponseRecorder {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if claims != nil {
		r.Use(func(c *gin.Context) { auth.SetClaims(c, *claims); c.Next() })
	}
	h := NewModerationHandler(service)
	suffix := "/claim"
	fn := h.Claim
	if decision {
		suffix = "/decisions"
		fn = h.Decide
	}
	r.POST("/content-reviews/:review_id"+suffix, fn)
	req := httptest.NewRequest("POST", "/content-reviews/"+reviewHTTPID+suffix, body).WithContext(ctx)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-ID", staffHTTPID)
	req.Header.Set("X-Role", "admin")
	req.Header.Set("Cookie", "access_token=unverified")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}
func checkModeration(t *testing.T, w *httptest.ResponseRecorder, status int) map[string]json.RawMessage {
	t.Helper()
	if w.Code != status || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("response %d %v %s", w.Code, w.Header(), w.Body)
	}
	var e map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &e); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(w.Body.String(), "PRIVATE") || strings.Contains(w.Body.String(), "driver") {
		t.Fatal("private response", w.Body)
	}
	codes := map[int]string{200: "20000", 400: "40001", 401: "40100", 403: "40300", 404: "40400", 409: "40900", 503: "50300"}
	if string(e["code"]) != codes[status] {
		t.Fatal("business code mismatch", w.Body)
	}
	if status != 200 && e["data"] != nil {
		t.Fatal("error data", w.Body)
	}
	return e
}
func TestModerationHTTPVerifiedActorAndReferenceOnlySuccess(t *testing.T) {
	cl := staffClaims()
	s := &moderationServiceDouble{}
	actorCheck := func(a community.Actor, c, r string) {
		if a.ID != cl.UserID || a.Role != cl.Role || !a.PremiumUntil.Equal(cl.PremiumUntil) || c != commandHTTPID || r != reviewHTTPID {
			t.Fatal(a, c, r)
		}
	}
	s.claim = func(_ context.Context, a community.Actor, c, r string) (reviewlifecycle.Outcome, error) {
		actorCheck(a, c, r)
		return reviewlifecycle.Outcome{ID: r}, nil
	}
	s.decide = func(_ context.Context, a community.Actor, c, r string, d reviewlifecycle.Decision) (reviewlifecycle.Outcome, error) {
		actorCheck(a, c, r)
		if d.ID != decisionHTTPID || d.Type != "rejected" || d.Category != "quality" || d.Reason == nil || *d.Reason != "PRIVATE REASON" || d.Comment == nil || *d.Comment != "PRIVATE COMMENT" {
			t.Fatal(d)
		}
		return reviewlifecycle.Outcome{ID: d.ID}, nil
	}
	for _, decision := range []bool{false, true} {
		body := fmt.Sprintf(`{"command_id":%q}`, commandHTTPID)
		if decision {
			body = decisionBody()
		}
		e := checkModeration(t, serveModeration(s, cl, decision, strings.NewReader(body), context.Background()), 200)
		var refs map[string]string
		if err := json.Unmarshal(e["data"], &refs); err != nil {
			t.Fatal(err)
		}
		size := 1
		if decision {
			size = 2
			if refs["decision_id"] != decisionHTTPID {
				t.Fatal(refs)
			}
		}
		if len(refs) != size || refs["review_id"] != reviewHTTPID {
			t.Fatal(refs)
		}
	}
}

type moderationUnreadBody struct{ t *testing.T }

func (b moderationUnreadBody) Read([]byte) (int, error) {
	b.t.Fatal("unauthorized body read")
	return 0, io.EOF
}
func TestModerationHTTPAuthorizesBeforeParsing(t *testing.T) {
	for _, cl := range []*auth.Claims{nil, {}, {UserID: staffHTTPID, Role: rbac.RoleUser}, {UserID: staffHTTPID, Role: "owner"}, {UserID: "not-an-id", Role: rbac.RoleAdmin}} {
		status := 401
		if cl != nil && cl.Role == rbac.RoleUser {
			status = 403
		}
		for _, decision := range []bool{false, true} {
			s := &moderationServiceDouble{}
			checkModeration(t, serveModeration(s, cl, decision, moderationUnreadBody{t}, context.Background()), status)
			if s.calls != 0 {
				t.Fatal("unauthorized invocation")
			}
		}
	}
}
func TestModerationHTTPStrictInputAndNoRecipientOverride(t *testing.T) {
	cases := []string{
		`{}`, `null`, `[]`, `{"command_id":null}`, `{"command_id":"00000000-0000-0000-0000-000000000000"}`,
		strings.Replace(decisionBody(), commandHTTPID, strings.ToUpper(commandHTTPID), 1),
		strings.Replace(decisionBody(), `"command_id":`, `"command_id":"`+commandHTTPID+`","command_id":`, 1),
		strings.Replace(decisionBody(), `"reason":"PRIVATE REASON"`, `"reason":"first","reason":"second"`, 1),
		decisionBody() + `{}`, strings.Replace(decisionBody(), `"reason_category":"quality"`, `"reason_category":null`, 1),
		strings.Replace(decisionBody(), `"reason":"PRIVATE REASON"`, `"reason":null`, 1),
		strings.Replace(decisionBody(), `"reason":"PRIVATE REASON"`, `"reason":"\u0000"`, 1),
		strings.Replace(decisionBody(), `"rejected"`, `"unknown"`, 1),
		strings.Repeat(" ", maxModerationBody) + decisionBody(), string([]byte{'{', '"', 0xff, '"', ':', '1', '}'}),
	}
	for _, field := range []string{"actor_id", "author_id", "recipient_id", "user_id", "content_id", "revision_id", "claimant_id"} {
		cases = append(cases, strings.TrimSuffix(decisionBody(), "}")+fmt.Sprintf(`,%q:%q}`, field, staffHTTPID))
	}
	for i, body := range cases {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			s := &moderationServiceDouble{}
			checkModeration(t, serveModeration(s, staffClaims(), true, strings.NewReader(body), context.Background()), 400)
			if s.calls != 0 {
				t.Fatal("malformed invoked service")
			}
		})
	}
	// Claim has only command_id; no decision fields or unknown keys.
	s := &moderationServiceDouble{}
	checkModeration(t, serveModeration(s, staffClaims(), false, strings.NewReader(decisionBody()), context.Background()), 400)
}
func TestModerationHTTPUnavailableApprovalErrorsAndCancellation(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
	}{{domain.ErrActorUnauthenticated, 401}, {domain.ErrPermissionDenied, 403}, {domain.ErrProblemNotFound, 404}, {reviewlifecycle.ErrInvalid, 400}, {reviewlifecycle.ErrConflict, 409}, {reviewlifecycle.ErrCommitUncertain, 503}, {errors.New("PRIVATE driver failure"), 503}, {reviewlifecycle.ErrUnavailable, 503}} {
		s := &moderationServiceDouble{decide: func(context.Context, community.Actor, string, string, reviewlifecycle.Decision) (reviewlifecycle.Outcome, error) {
			return reviewlifecycle.Outcome{}, tc.err
		}}
		checkModeration(t, serveModeration(s, staffClaims(), true, strings.NewReader(decisionBody()), context.Background()), tc.status)
	}
	approved := fmt.Sprintf(`{"command_id":%q,"decision_id":%q,"decision":"approved"}`, commandHTTPID, decisionHTTPID)
	s := &moderationServiceDouble{decide: func(_ context.Context, _ community.Actor, _, _ string, d reviewlifecycle.Decision) (reviewlifecycle.Outcome, error) {
		if d.Type != "approved" {
			t.Fatal(d)
		}
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
	}}
	checkModeration(t, serveModeration(s, staffClaims(), true, strings.NewReader(approved), context.Background()), 503)
	ctx, cancel := context.WithCancel(context.Background())
	s.decide = func(context.Context, community.Actor, string, string, reviewlifecycle.Decision) (reviewlifecycle.Outcome, error) {
		cancel()
		return reviewlifecycle.Outcome{ID: decisionHTTPID}, nil
	}
	checkModeration(t, serveModeration(s, staffClaims(), true, strings.NewReader(decisionBody()), ctx), 503)
	checkModeration(t, serveModeration(nil, staffClaims(), true, strings.NewReader(decisionBody()), context.Background()), 503)
	s.decide = func(context.Context, community.Actor, string, string, reviewlifecycle.Decision) (reviewlifecycle.Outcome, error) {
		return reviewlifecycle.Outcome{ID: reviewHTTPID}, nil
	}
	checkModeration(t, serveModeration(s, staffClaims(), true, strings.NewReader(decisionBody()), context.Background()), 503)
}

func TestModerationHTTPChangesRequestedUsesExistingValidation(t *testing.T) {
	s := &moderationServiceDouble{decide: func(_ context.Context, _ community.Actor, _, _ string, d reviewlifecycle.Decision) (reviewlifecycle.Outcome, error) {
		if d.Type != "changes_requested" || d.Category != "" || d.Reason != nil || d.Comment == nil || *d.Comment != "PRIVATE COMMENT" {
			t.Fatal(d)
		}
		return reviewlifecycle.Outcome{ID: d.ID}, nil
	}}
	body := fmt.Sprintf(`{"command_id":%q,"decision_id":%q,"decision":"changes_requested","reason":null,"comment":"PRIVATE COMMENT"}`, commandHTTPID, decisionHTTPID)
	checkModeration(t, serveModeration(s, staffClaims(), true, strings.NewReader(body), context.Background()), 200)
	for _, comment := range []string{`null`, `"   "`} {
		bad := strings.Replace(body, `"comment":"PRIVATE COMMENT"`, `"comment":`+comment, 1)
		checkModeration(t, serveModeration(s, staffClaims(), true, strings.NewReader(bad), context.Background()), 400)
	}
	if s.calls != 1 {
		t.Fatal("invalid change-request comment reached service")
	}
}
func TestModerationHTTPRejectsInvalidReviewPathBeforeBody(t *testing.T) {
	s := &moderationServiceDouble{}
	h := NewModerationHandler(s)
	for _, id := range []string{"1", "00000000-0000-0000-0000-000000000000", strings.ToUpper(reviewHTTPID)} {
		r := gin.New()
		r.Use(func(c *gin.Context) { auth.SetClaims(c, *staffClaims()); c.Next() })
		r.POST("/reviews/:review_id/claim", h.Claim)
		req := httptest.NewRequest("POST", "/reviews/"+id+"/claim", moderationUnreadBody{t})
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		checkModeration(t, w, 400)
	}
	if s.calls != 0 {
		t.Fatal("invalid review path invoked application")
	}
}

type moderationCancelBody struct{ cancel context.CancelFunc }

func (b moderationCancelBody) Read([]byte) (int, error) { b.cancel(); return 0, context.Canceled }
func TestModerationHTTPBodyReadCancellationIsUnavailable(t *testing.T) {
	for _, decision := range []bool{false, true} {
		ctx, cancel := context.WithCancel(context.Background())
		service := &moderationServiceDouble{}
		checkModeration(t, serveModeration(service, staffClaims(), decision, moderationCancelBody{cancel}, ctx), 503)
		cancel()
		if service.calls != 0 {
			t.Fatal("canceled body invoked business work")
		}
	}
}
