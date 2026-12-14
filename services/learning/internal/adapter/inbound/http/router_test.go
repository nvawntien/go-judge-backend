package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/application/port/inbound"
	"go-judge-system/services/learning/internal/application/port/outbound"
	learning "go-judge-system/services/learning/internal/application/usecase/learning"
	"go-judge-system/services/learning/internal/domain"
)

const bodyLimit = 1 << 20

var clock = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

type progressKey struct{ user, id string }
type fixtureStore struct {
	roads                    map[string]domain.Roadmap
	progress                 map[progressKey]domain.Progress
	calls, writes, lookahead int
	failure                  error
	inspect                  func(context.Context)
}

func fixture() (inbound.LearningUseCase, *fixtureStore) {
	store := &fixtureStore{roads: map[string]domain.Roadmap{}, progress: map[progressKey]domain.Progress{}}
	for _, track := range []contenttrack.Track{contenttrack.DSA, contenttrack.BeyondLeetcode} {
		id := string(track)
		store.roads[id] = domain.Roadmap{ID: id, Title: "Safe roadmap", OwnerID: "owner", Track: track, Published: true, Nodes: []domain.Node{
			{ID: "a", Title: "Safe A", Reading: "PRIVATE_READING", Resources: []domain.Resource{{Title: "PRIVATE_RESOURCE", URL: "https://example.org/PRIVATE_URL"}}},
			{ID: "b", Title: "Safe B", Prerequisites: []string{"a"}, Reading: "PRIVATE_READING_B", Practice: []domain.Item{{Kind: domain.Quiz, ID: "PRIVATE_QUIZ"}}},
		}}
	}
	draft := store.roads[string(contenttrack.DSA)].Clone()
	draft.ID = "draft"
	draft.Published = false
	store.roads[draft.ID] = draft
	return learning.NewService(store), store
}
func (s *fixtureStore) Transact(ctx context.Context, f func(outbound.LearningTx) error) error {
	s.calls++
	if s.inspect != nil {
		s.inspect(ctx)
	}
	if s.failure != nil {
		return s.failure
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// This fixture only mutates at the final successful write in these scenarios.
	return f(s)
}
func (s *fixtureStore) Roadmap(id string) (domain.Roadmap, error) {
	r, ok := s.roads[id]
	if !ok {
		return r, domain.ErrNotFound
	}
	return r.Clone(), nil
}
func (s *fixtureStore) PutRoadmap(r domain.Roadmap) error {
	s.writes++
	s.roads[r.ID] = r.Clone()
	return nil
}
func (s *fixtureStore) Progress(u, id string) (domain.Progress, error) {
	return s.progress[progressKey{u, id}].Clone(), nil
}
func (s *fixtureStore) PutProgress(u, id string, p domain.Progress) error {
	s.writes++
	s.progress[progressKey{u, id}] = p.Clone()
	return nil
}
func (s *fixtureStore) Followed(u string) ([]string, error) {
	ids := []string{}
	for k, p := range s.progress {
		if k.user == u && p.Followed {
			ids = append(ids, k.id)
		}
	}
	return ids, nil
}
func (s *fixtureStore) Solved(string) (map[domain.Item]bool, error) {
	return map[domain.Item]bool{}, nil
}
func (s *fixtureStore) MarkSolved(string, domain.Item) error {
	panic("HTTP must not mark solved facts")
}
func (s *fixtureStore) PublishedRoadmaps(after string, track contenttrack.Track, limit int) ([]domain.Roadmap, error) {
	s.lookahead = limit
	ids := []string{}
	for id, r := range s.roads {
		if r.Published && id > after && (track == "" || r.Track == track) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	result := []domain.Roadmap{}
	for _, id := range ids {
		if len(result) == limit {
			break
		}
		result = append(result, s.roads[id].Clone())
	}
	return result, nil
}
func verified(claims auth.Claims) gin.HandlerFunc {
	return func(c *gin.Context) { auth.SetClaims(c, claims); c.Next() }
}
func route(s inbound.LearningUseCase, claims auth.Claims) *gin.Engine {
	return newRouter(s, verified(claims), func() time.Time { return clock })
}
func user(id string) auth.Claims  { return auth.Claims{UserID: id, Role: rbac.RoleUser} }
func staff(id string) auth.Claims { return auth.Claims{UserID: id, Role: rbac.RoleModerator} }
func send(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-User-ID", "spoof")
	req.Header.Set("X-Role", "admin")
	req.Header.Set("X-Premium-Until", "9999999999")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}
func status(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	if w.Code != want {
		t.Fatalf("status %d want %d: %s", w.Code, want, w.Body)
	}
	if w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal("missing no-store")
	}
	var envelope struct {
		Status string `json:"status"`
		Code   int    `json:"code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || envelope.Status == "" || envelope.Code == 0 {
		t.Fatalf("missing standard envelope: %s", w.Body)
	}
}
func noPrivate(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	for _, secret := range []string{"PRIVATE_", "\"content\"", "\"OwnerID\"", "\"owner_id\""} {
		if strings.Contains(w.Body.String(), secret) {
			t.Fatalf("private data leaked (%s): %s", secret, w.Body)
		}
	}
}
func data(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var env struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	return env.Data
}

func TestConstructionFailsClosed(t *testing.T) {
	s, _ := fixture()
	for _, tc := range []struct {
		svc inbound.LearningUseCase
		mw  gin.HandlerFunc
	}{{s, nil}, {nil, verified(user("u"))}} {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("nil dependency allowed")
				}
			}()
			NewRouter(tc.svc, tc.mw)
		}()
	}
}
func TestPublicAlwaysGuestAndPrivateRequiresClaims(t *testing.T) {
	gin.SetMode(gin.TestMode)
	s, _ := fixture()
	r := route(s, auth.Claims{UserID: "admin", Role: rbac.RoleAdmin, PremiumUntil: clock.Add(time.Hour)})
	for _, path := range []string{"/api/v1/learning/roadmaps/beyond-leetcode", "/api/v1/learning/roadmaps/beyond-leetcode/nodes/a", "/api/v1/learning/roadmaps"} {
		w := send(r, "GET", path, "")
		status(t, w, 200)
		noPrivate(t, w)
	}
	// Even a middleware that forgets to abort cannot turn spoofed headers into Claims.
	untrusted := newRouter(s, func(c *gin.Context) { c.Next() }, func() time.Time { return clock })
	for _, path := range []string{"/api/v1/me/learning/roadmaps/dsa", "/api/v1/me/learning/continue", "/api/v1/admin/learning/templates"} {
		w := send(untrusted, "GET", path, "")
		status(t, w, 401)
		noPrivate(t, w)
	}
	for _, claims := range []auth.Claims{{UserID: "u", Role: "invalid"}, {UserID: " ", Role: rbac.RoleAdmin}} {
		w := send(route(s, claims), "GET", "/api/v1/me/learning/roadmaps/dsa", "")
		if w.Code != 401 && w.Code != 403 {
			t.Fatal(w.Code)
		}
	}
}
func TestPremiumExpiryAndLockedNodes(t *testing.T) {
	s, store := fixture()
	for _, expiry := range []time.Time{clock.Add(time.Second), clock, clock.Add(-time.Second), {}} {
		claims := user("learner")
		claims.PremiumUntil = expiry
		r := route(s, claims)
		w := send(r, "GET", "/api/v1/me/learning/roadmaps/beyond-leetcode/nodes/a", "")
		status(t, w, 200)
		if expiry.After(clock) {
			if !strings.Contains(w.Body.String(), "PRIVATE_READING") {
				t.Fatal("full content absent")
			}
		} else {
			noPrivate(t, w)
		}
		locked := send(r, "GET", "/api/v1/me/learning/roadmaps/beyond-leetcode/nodes/b", "")
		status(t, locked, 200)
		noPrivate(t, locked)
		want := 403
		if expiry.After(clock) {
			want = 200
		}
		status(t, send(r, "POST", "/api/v1/me/learning/roadmaps/beyond-leetcode/nodes/a/reading", "{}"), want)
	}
	if store.writes != 1 {
		t.Fatalf("denied reading wrote state: %d", store.writes)
	}
}
func TestPublicationAndAdminOwnership(t *testing.T) {
	s, store := fixture()
	for _, claims := range []auth.Claims{staff("owner"), staff("other"), {UserID: "admin", Role: rbac.RoleAdmin}, user("u")} {
		r := route(s, claims)
		status(t, send(r, "GET", "/api/v1/me/learning/roadmaps/draft", ""), 404)
		want := 200
		if claims.Role == rbac.RoleUser || claims.UserID == "other" {
			want = 403
		}
		w := send(r, "GET", "/api/v1/admin/learning/roadmaps/draft", "")
		status(t, w, want)
		if want != 200 {
			noPrivate(t, w)
		} else if !strings.Contains(w.Body.String(), "PRIVATE_READING") {
			t.Fatal("author definition absent")
		}
		var envelope struct {
			Data map[string]any `json:"data"`
		}
		own := send(route(s, staff("owner")), "GET", "/api/v1/admin/learning/roadmaps/draft", "")
		if err := json.Unmarshal(own.Body.Bytes(), &envelope); err != nil {
			t.Fatal(err)
		}
		envelope.Data["title"] = "Updated"
		bytes, _ := json.Marshal(envelope.Data)
		status(t, send(r, "PUT", "/api/v1/admin/learning/roadmaps/draft", string(bytes)), want)
		if store.roads["draft"].OwnerID != "owner" {
			t.Fatal("owner changed")
		}
	}
	owner := route(s, staff("owner"))
	status(t, send(owner, "PUT", "/api/v1/admin/learning/roadmaps/draft", `{"id":"wrong"}`), 400)
	status(t, send(owner, "POST", "/api/v1/admin/learning/roadmaps", `{"id":"dsa","title":"Duplicate","track":"dsa","nodes":[{"id":"a","title":"A","reading":"reading"}]}`), 409)
	body := `{"id":"new","title":"New","track":"dsa","published":false,"nodes":[{"id":"a","title":"A","reading":"reading","practice":[],"resources":[],"prerequisites":[]}]}`
	status(t, send(owner, "POST", "/api/v1/admin/learning/roadmaps", body), 201)
	if store.roads["new"].OwnerID != "owner" {
		t.Fatal("create ownership not from claims")
	}
}
func TestStrictJSONAndBodyBudget(t *testing.T) {
	s, store := fixture()
	r := route(s, staff("owner"))
	follow := "/api/v1/me/learning/roadmaps/dsa/follow"
	for _, body := range []string{"", `null`, `[]`, `{}`, `{"followed":null}`, `{"followed":"true"}`, `{"followed":true,"user_id":"victim"}`, `{"followed":true} {}`, `{"followed":false} garbage`} {
		status(t, send(r, "PUT", follow, body), 400)
	}
	for _, body := range []string{`{"solved":true}`, `{"reading_done":true}`, `null`, `{} {}`} {
		status(t, send(r, "POST", "/api/v1/me/learning/roadmaps/dsa/nodes/a/reading", body), 400)
	}
	for _, body := range []string{`{"owner_id":"victim"}`, `{"nodes":[{"id":"a","unknown":true}]}`, `{"nodes":[{"practice":[{"kind":"quiz","id":"q","solved":true}]}]}`} {
		status(t, send(r, "POST", "/api/v1/admin/learning/roadmaps", body), 400)
	}
	req := httptest.NewRequest("PUT", follow, strings.NewReader(`{"followed":true}`))
	req.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	status(t, w, 400)
	// Whitespace counts toward the limit even after a valid first object.
	status(t, send(r, "PUT", follow, `{"followed":true}`+strings.Repeat(" ", bodyLimit)), 413)
	if store.writes != 0 {
		t.Fatalf("malformed body had effects: %d", store.writes)
	}
	body := `{"followed":false}`
	body += strings.Repeat(" ", bodyLimit-len(body))
	status(t, send(r, "PUT", follow, body), 200)
}
func TestPersonalProgressAndNoSolvedEndpoint(t *testing.T) {
	s, store := fixture()
	alice := route(s, user("alice"))
	bob := route(s, user("bob"))
	status(t, send(alice, "PUT", "/api/v1/me/learning/roadmaps/dsa/follow", `{"followed":true}`), 200)
	status(t, send(alice, "POST", "/api/v1/me/learning/roadmaps/dsa/nodes/b/reading", `{}`), 409)
	status(t, send(alice, "POST", "/api/v1/me/learning/roadmaps/dsa/nodes/a/reading", `{}`), 200)
	for _, r := range []*gin.Engine{alice, bob} {
		w := send(r, "GET", "/api/v1/me/learning/continue", "")
		status(t, w, 200)
		items := data(t, w)["items"].([]any)
		if r == alice {
			if len(items) != 1 {
				t.Fatal(items)
			}
			v := items[0].(map[string]any)
			if v["completed"] != float64(1) || v["next"].(map[string]any)["id"] != "b" {
				t.Fatal(v)
			}
		} else if len(items) != 0 {
			t.Fatal("progress crossed identity")
		}
	}
	if store.progress[progressKey{"spoof", "dsa"}].Followed {
		t.Fatal("used spoof header")
	}
	for _, prefix := range []string{"/api/v1/learning", "/api/v1/me/learning", "/api/v1/admin/learning"} {
		w := send(alice, "POST", prefix+"/roadmaps/dsa/nodes/a/solved", `{}`)
		if w.Code != 404 {
			t.Fatal("solved fact route exposed")
		}
	}
	status(t, send(alice, "PUT", "/api/v1/me/learning/roadmaps/dsa/follow", `{"followed":false}`), 200)
	status(t, send(alice, "PUT", "/api/v1/me/learning/roadmaps/dsa/follow", `{"followed":false}`), 200)
}
func TestCatalogSafePaginationAndLimits(t *testing.T) {
	s, store := fixture()
	r := route(s, staff("owner"))
	w := send(r, "GET", "/api/v1/me/learning/roadmaps", "")
	status(t, w, 200)
	noPrivate(t, w)
	if store.lookahead != 21 {
		t.Fatalf("default limit lookahead: %d", store.lookahead)
	}
	first := send(r, "GET", "/api/v1/me/learning/roadmaps?limit=1", "")
	status(t, first, 200)
	noPrivate(t, first)
	page := data(t, first)
	cursor := page["next_cursor"].(string)
	if cursor == "" {
		t.Fatal("missing next cursor")
	}
	second := send(r, "GET", "/api/v1/me/learning/roadmaps?limit=1&after="+cursor, "")
	status(t, second, 200)
	if data(t, second)["next_cursor"] != "" {
		t.Fatal("terminal cursor")
	}
	filtered := send(r, "GET", "/api/v1/me/learning/roadmaps?track=dsa&limit=50", "")
	status(t, filtered, 200)
	if len(data(t, filtered)["items"].([]any)) != 1 {
		t.Fatal("track filter")
	}
	for _, query := range []string{"limit=0", "limit=-1", "limit=51", "limit=oops", "limit=", "track=unknown"} {
		status(t, send(r, "GET", "/api/v1/learning/roadmaps?"+query, ""), 400)
	}
}
func TestStaffTemplatesOnly(t *testing.T) {
	s, _ := fixture()
	for _, claims := range []auth.Claims{user("u"), staff("owner"), {UserID: "a", Role: rbac.RoleAdmin}} {
		w := send(route(s, claims), "GET", "/api/v1/admin/learning/templates", "")
		want := 200
		if claims.Role == rbac.RoleUser {
			want = 403
		}
		status(t, w, want)
		if want == 200 {
			items := data(t, w)["items"].([]any)
			if len(items) != 3 {
				t.Fatal(items)
			}
			for _, item := range items {
				if item.(map[string]any)["published"] != false {
					t.Fatal("template auto-published")
				}
			}
		} else {
			noPrivate(t, w)
		}
	}
}
func TestDeadlineAndSanitizedErrors(t *testing.T) {
	s, store := fixture()
	r := route(s, user("u"))
	path := "/api/v1/me/learning/roadmaps/dsa"
	store.inspect = func(ctx context.Context) {
		deadline, ok := ctx.Deadline()
		remaining := time.Until(deadline)
		if !ok || remaining <= 4*time.Second || remaining > 5*time.Second {
			t.Fatalf("deadline %v %v", ok, remaining)
		}
	}
	status(t, send(r, "GET", path, ""), 200)
	store.inspect = nil
	for _, tc := range []struct {
		err  error
		code int
	}{{context.DeadlineExceeded, 504}, {context.Canceled, 503}, {errors.New("SQL password=secret SELECT private"), 500}} {
		store.failure = tc.err
		w := send(r, "GET", path, "")
		status(t, w, tc.code)
		if strings.Contains(w.Body.String(), "SQL") || strings.Contains(w.Body.String(), "secret") {
			t.Fatal("storage error leaked")
		}
	}
	store.failure = nil
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	req := httptest.NewRequest("GET", path, nil).WithContext(ctx)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	status(t, w, 504)
	// An earlier upstream budget must not be lengthened to five seconds.
	store.inspect = func(ctx context.Context) {
		deadline, _ := ctx.Deadline()
		if time.Until(deadline) > time.Second {
			t.Fatal("upstream deadline lengthened")
		}
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), time.Second)
	defer cancel2()
	req = httptest.NewRequest("GET", path, nil).WithContext(ctx2)
	w = httptest.NewRecorder()
	r.ServeHTTP(w, req)
	status(t, w, 200)
}
