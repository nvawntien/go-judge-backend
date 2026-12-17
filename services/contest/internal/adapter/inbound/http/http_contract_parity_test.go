package http

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/contest/internal/adapter/inbound/http/handler"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

const (
	contractContestID = "a0000000-0000-4000-8000-000000000001"
	contractUserID    = "a0000000-0000-4000-8000-000000000002"
)

type contractReadStore struct{ views []application.ContestView }

type contractResultTx struct {
	application.ResultsTx
	now      time.Time
	contest  *domain.Contest
	schedule *domain.Schedule
	state    domain.ResultState
}

func (tx *contractResultTx) Now() (time.Time, error)                  { return tx.now, nil }
func (tx *contractResultTx) Contest() (*domain.Contest, error)        { return tx.contest, nil }
func (tx *contractResultTx) Schedule(int64) (*domain.Schedule, error) { return tx.schedule, nil }
func (tx *contractResultTx) ResultState() (domain.ResultState, error) { return tx.state, nil }
func (tx *contractResultTx) Participants() ([]string, error)          { return []string{}, nil }
func (tx *contractResultTx) Projections() ([]domain.StandingSubmission, error) {
	return []domain.StandingSubmission{}, nil
}

type contractResultStore struct{ tx *contractResultTx }

func (s contractResultStore) Transact(_ context.Context, _ string, fn func(application.Tx) error) error {
	return fn(s.tx)
}

func (s contractReadStore) List(_ context.Context, page, size int) ([]application.ContestView, int64, error) {
	confirmed := make([]application.ContestView, 0, len(s.views))
	for _, v := range s.views {
		if v.Confirmed {
			confirmed = append(confirmed, v)
		}
	}
	start := (page - 1) * size
	if start >= len(confirmed) {
		return []application.ContestView{}, int64(len(confirmed)), nil
	}
	end := start + size
	if end > len(confirmed) {
		end = len(confirmed)
	}
	return append([]application.ContestView(nil), confirmed[start:end]...), int64(len(confirmed)), nil
}

func (s contractReadStore) ListAdmin(_ context.Context, page, size int) ([]application.ContestView, int64, error) {
	start := (page - 1) * size
	if start >= len(s.views) {
		return []application.ContestView{}, int64(len(s.views)), nil
	}
	end := start + size
	if end > len(s.views) {
		end = len(s.views)
	}
	return append([]application.ContestView(nil), s.views[start:end]...), int64(len(s.views)), nil
}

func (s contractReadStore) Detail(_ context.Context, id string, admin bool) (application.ContestView, error) {
	for _, view := range s.views {
		if view.ID == id {
			if !admin && !view.Confirmed {
				return application.ContestView{}, application.ErrNotFound
			}
			return view, nil
		}
	}
	return application.ContestView{}, application.ErrNotFound
}

func contractView(now time.Time, confirmed bool) application.ContestView {
	start := now.Add(time.Hour).UTC()
	schedule := domain.NewSchedule(start, []int64{2, 3, 4, 5})
	if confirmed {
		schedule.Revision = 1
	} else {
		schedule.Revision = 0
	}
	return application.ContestView{
		ID:       contractContestID,
		Metadata: domain.Metadata{Title: "Parity Cup", Draft: schedule, CreatedAt: now.UTC()},
		Schedule: schedule, Confirmed: confirmed, Now: now.UTC(),
		Results: domain.ResultState{Rows: []domain.Standing{}},
	}
}

func contractRouter(views []application.ContestView, protectedReady bool, authn gin.HandlerFunc) *gin.Engine {
	queries := application.NewQueries(nil, contractReadStore{views: views})
	return NewRouter(Services{Queries: queries, ProtectedReady: protectedReady}, authn, func(context.Context) error { return nil })
}

func contractRouterWithResults(view application.ContestView) *gin.Engine {
	queries := application.NewQueries(nil, contractReadStore{views: []application.ContestView{view}})
	tx := &contractResultTx{
		now: view.Now, contest: &domain.Contest{ID: view.ID, CurrentRevision: view.Schedule.Revision},
		schedule: &view.Schedule, state: domain.ResultState{Revision: 7, Rows: []domain.Standing{}},
	}
	results := application.NewResults(contractResultStore{tx: tx}, func() (string, error) { return "a0000000-0000-4000-8000-000000000003", nil }, nil)
	return NewRouter(Services{Queries: queries, Results: results}, nil, nil)
}

func contractAuth(role rbac.Role, userID string) gin.HandlerFunc {
	return func(c *gin.Context) { auth.SetClaims(c, auth.Claims{Role: role, UserID: userID}); c.Next() }
}

func contractRequest(router http.Handler, method, path, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	router.ServeHTTP(recorder, request)
	return recorder
}

func decodeEnvelope(t *testing.T, recorder *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var got map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &got); err != nil {
		t.Fatalf("invalid response JSON %q: %v", recorder.Body.String(), err)
	}
	return got
}

func TestContestCatalogAndDetailWireParity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	router := contractRouter([]application.ContestView{contractView(now, true)}, true, contractAuth(rbac.RoleUser, contractUserID))

	list := contractRequest(router, http.MethodGet, "/api/v1/contests?page=1&page_size=20", "")
	if list.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", list.Code, list.Body.String())
	}
	envelope := decodeEnvelope(t, list)
	if envelope["status"] != "success" || envelope["code"] != float64(20003) {
		t.Fatalf("list envelope=%v", envelope)
	}
	data := envelope["data"].(map[string]any)
	items := data["items"].([]any)
	if len(items) != 1 || data["page"] != float64(1) || data["page_size"] != float64(20) || data["total"] != float64(1) {
		t.Fatalf("list data=%v", data)
	}
	contest := items[0].(map[string]any)
	if contest["contest_id"] != contractContestID || contest["title"] != "Parity Cup" || contest["schedule_revision"] != "1" || contest["state"] != "upcoming" {
		t.Fatalf("contest fields=%v", contest)
	}
	if got := contest["problem_ids"].([]any); len(got) != 0 {
		t.Fatalf("future problem IDs leaked from list: %v", got)
	}
	capabilities := contest["capabilities"].(map[string]any)
	if capabilities["submission"] != false || capabilities["reminders"] != false || capabilities["registration"] != true {
		t.Fatalf("capabilities=%v", capabilities)
	}

	detail := contractRequest(router, http.MethodGet, "/api/v1/contests/"+contractContestID, "")
	if detail.Code != http.StatusOK {
		t.Fatalf("detail status=%d body=%s", detail.Code, detail.Body.String())
	}
	detailData := decodeEnvelope(t, detail)["data"].(map[string]any)
	if got := detailData["problem_ids"].([]any); len(got) != 0 {
		t.Fatalf("pre-start problem IDs leaked from detail: %v", got)
	}
}

func TestContestBeforeStartDoesNotRevealSelectedProblemIDs(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	view := contractView(now, true)
	router := contractRouter([]application.ContestView{view}, true, nil)
	for _, path := range []string{"/api/v1/contests", "/api/v1/contests/" + contractContestID} {
		recorder := contractRequest(router, http.MethodGet, path, "")
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", path, recorder.Code, recorder.Body.String())
		}
		var target map[string]any
		if path == "/api/v1/contests" {
			target = decodeEnvelope(t, recorder)["data"].(map[string]any)["items"].([]any)[0].(map[string]any)
		} else {
			target = decodeEnvelope(t, recorder)["data"].(map[string]any)
		}
		if got := target["problem_ids"].([]any); len(got) != 0 {
			t.Fatalf("%s exposed pre-start IDs: %v", path, got)
		}
	}
}

func TestContestDetailSerializesLargeProblemIDsAsExactDecimalStrings(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	view := contractView(now, true)
	view.Now = view.Schedule.StartsAt
	view.Schedule.ProblemIDs = []int64{math.MaxInt64, 3, 4, 5}
	router := contractRouter([]application.ContestView{view}, true, nil)
	recorder := contractRequest(router, http.MethodGet, "/api/v1/contests/"+contractContestID, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	data := decodeEnvelope(t, recorder)["data"].(map[string]any)
	ids := data["problem_ids"].([]any)
	if len(ids) != 4 || ids[0] != "9223372036854775807" || ids[1] != "3" || ids[2] != "4" || ids[3] != "5" {
		t.Fatalf("problem_ids=%v", ids)
	}
	t.Logf("recorded detail response: status=%d contest_id=%q problem_ids=%v", recorder.Code, data["contest_id"], ids)
}

func TestContestStandingsRouteKeepsRevisionIDsAndEmptyArrays(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	view := contractView(now.Add(-2*time.Hour), true)
	view.Now = now
	router := contractRouterWithResults(view)
	recorder := contractRequest(router, http.MethodGet, "/api/v1/contests/"+contractContestID+"/standings", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	data := decodeEnvelope(t, recorder)["data"].(map[string]any)
	if data["schedule_revision"] != "1" || data["standings_revision"] != "7" || data["finalized"] != false {
		t.Fatalf("standings metadata=%v", data)
	}
	if rows, ok := data["rows"].([]any); !ok || rows == nil || len(rows) != 0 {
		t.Fatalf("empty standings rows must be [], got %#v", data["rows"])
	}
}

func TestEmptyContestCatalogUsesArray(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := contractRouter(nil, false, nil)
	recorder := contractRequest(router, http.MethodGet, "/api/v1/contests", "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	data := decodeEnvelope(t, recorder)["data"].(map[string]any)
	if items, ok := data["items"].([]any); !ok || items == nil || len(items) != 0 {
		t.Fatalf("empty catalog items must be [], got %#v", data["items"])
	}
}

func TestContestManagementRequiresCanonicalIdentityAndExactAdminRole(t *testing.T) {
	gin.SetMode(gin.TestMode)
	view := contractView(time.Now().UTC(), false)
	for _, path := range []string{"/api/v1/admin/contests", "/api/v1/admin/contests/" + contractContestID} {
		for _, test := range []struct {
			name   string
			role   rbac.Role
			userID string
			want   int
		}{
			{"admin", rbac.RoleAdmin, contractUserID, http.StatusOK},
			{"moderator excluded", rbac.RoleModerator, contractUserID, http.StatusForbidden},
			{"unknown role excluded", rbac.Role("owner"), contractUserID, http.StatusForbidden},
			{"noncanonical identity", rbac.RoleAdmin, "A0000000-0000-4000-8000-000000000002", http.StatusUnauthorized},
		} {
			t.Run(path+"_"+test.name, func(t *testing.T) {
				router := contractRouter([]application.ContestView{view}, true, contractAuth(test.role, test.userID))
				recorder := contractRequest(router, http.MethodGet, path, "")
				if recorder.Code != test.want {
					t.Fatalf("status=%d want=%d body=%s", recorder.Code, test.want, recorder.Body.String())
				}
				if test.want != http.StatusOK {
					return
				}
				if path == "/api/v1/admin/contests" {
					items := decodeEnvelope(t, recorder)["data"].(map[string]any)["items"].([]any)
					if len(items) != 1 || items[0].(map[string]any)["state"] != "draft" {
						t.Fatalf("expected private draft in admin contest list, got %v", items)
					}
					return
				}
				data := decodeEnvelope(t, recorder)["data"].(map[string]any)
				if data["state"] != "draft" || len(data["problem_ids"].([]any)) != 4 {
					t.Fatalf("admin draft view=%v", data)
				}
			})
		}
	}
}

func TestLegacyContestManagementDetailAnchor(t *testing.T) {
	gin.SetMode(gin.TestMode)
	view := contractView(time.Now().UTC(), false)
	path := "/api/v1/admin/contests/" + contractContestID
	for _, test := range []struct {
		name   string
		role   rbac.Role
		userID string
		want   int
	}{
		{"admin", rbac.RoleAdmin, contractUserID, http.StatusOK},
	} {
		t.Run(test.name, func(t *testing.T) {
			router := contractRouter([]application.ContestView{view}, true, contractAuth(test.role, test.userID))
			recorder := contractRequest(router, http.MethodGet, path, "")
			if recorder.Code != test.want {
				t.Fatalf("status=%d want=%d body=%s", recorder.Code, test.want, recorder.Body.String())
			}
			if test.want != http.StatusOK {
				envelope := decodeEnvelope(t, recorder)
				wantMessage := "admin required"
				wantCode := float64(40300)
				if test.want == http.StatusUnauthorized {
					wantMessage, wantCode = "trusted session required", 40100
				}
				if envelope["status"] != "error" || envelope["code"] != wantCode || envelope["msg"] != wantMessage {
					t.Fatalf("auth envelope=%v want code=%v msg=%q", envelope, wantCode, wantMessage)
				}
			}
		})
	}
}

func TestContestProtectedRoutesFailClosedForReadinessAndRevocation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	view := contractView(time.Now().UTC(), true)
	path := "/api/v1/contests/" + contractContestID + "/registration"
	if got := contractRequest(contractRouter([]application.ContestView{view}, false, contractAuth(rbac.RoleUser, contractUserID)), http.MethodGet, path, ""); got.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness status=%d body=%s", got.Code, got.Body.String())
	} else {
		envelope := decodeEnvelope(t, got)
		if envelope["code"] != float64(50300) || envelope["msg"] != "contest authenticated access unavailable" {
			t.Fatalf("readiness envelope=%v", envelope)
		}
	}
	revoked := gin.HandlerFunc(func(c *gin.Context) {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"status": "error", "code": 40100, "msg": "trusted session required"})
	})
	if got := contractRequest(contractRouter([]application.ContestView{view}, true, revoked), http.MethodGet, path, ""); got.Code != http.StatusUnauthorized {
		t.Fatalf("revoked status=%d body=%s", got.Code, got.Body.String())
	} else if envelope := decodeEnvelope(t, got); envelope["msg"] != "trusted session required" || envelope["code"] != float64(40100) {
		t.Fatalf("revoked envelope=%v", envelope)
	}
	missingClaims := gin.HandlerFunc(func(c *gin.Context) { c.Next() })
	if got := contractRequest(contractRouter([]application.ContestView{view}, true, missingClaims), http.MethodGet, path, ""); got.Code != http.StatusUnauthorized {
		t.Fatalf("missing claims status=%d body=%s", got.Code, got.Body.String())
	} else if envelope := decodeEnvelope(t, got); envelope["msg"] != "trusted session required" || envelope["code"] != float64(40100) {
		t.Fatalf("missing claims envelope=%v", envelope)
	}
}

func TestRegistrationDecoderBoundsAndStrictness(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := contractRouter(nil, true, contractAuth(rbac.RoleUser, contractUserID))
	path := "/api/v1/contests/" + contractContestID + "/registrations"
	for _, test := range []struct {
		name, body string
		want       int
	}{
		{"unknown field", `{"unexpected":true}`, http.StatusBadRequest},
		{"second JSON object", `{} {}`, http.StatusBadRequest},
		{"oversized body", `{"padding":"` + strings.Repeat("x", 33<<10) + `"}`, http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			recorder := contractRequest(router, http.MethodPost, path, test.body)
			if recorder.Code != test.want {
				t.Fatalf("status=%d want=%d body=%s", recorder.Code, test.want, recorder.Body.String())
			}
			envelope := decodeEnvelope(t, recorder)
			if envelope["status"] != "error" || envelope["code"] != float64(40001) || envelope["msg"] != "invalid contest request" {
				t.Fatalf("%s error envelope=%v", test.name, envelope)
			}
			t.Logf("recorded strict-request response: case=%q status=%d code=%v msg=%q", test.name, recorder.Code, envelope["code"], envelope["msg"])
		})
	}
}

func TestDecodeObjectPreservesEmptyStructNullCompatibility(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/", strings.NewReader("null"))
	var request struct{}
	if err := handler.DecodeRequest(c, &request); err != nil {
		t.Fatalf("empty registration request null should retain json.Decoder empty-struct behavior: %v", err)
	}
}

func TestContestQueryErrorsUseStablePublicEnvelope(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := contractRouter(nil, false, nil)
	for _, test := range []struct {
		path   string
		status int
		code   float64
		msg    string
	}{
		{"/api/v1/contests?page=0", http.StatusBadRequest, 40001, "invalid contest request"},
		{"/api/v1/contests/invalid", http.StatusBadRequest, 40001, "invalid contest request"},
		{"/api/v1/contests/" + contractContestID, http.StatusNotFound, 40400, "contest not found"},
	} {
		recorder := contractRequest(router, http.MethodGet, test.path, "")
		if recorder.Code != test.status {
			t.Fatalf("%s status=%d want=%d body=%s", test.path, recorder.Code, test.status, recorder.Body.String())
		}
		envelope := decodeEnvelope(t, recorder)
		if envelope["status"] != "error" || envelope["code"] != test.code || envelope["msg"] != test.msg {
			t.Fatalf("%s envelope=%v want code=%v msg=%q", test.path, envelope, test.code, test.msg)
		}
	}
}

func TestPageSizeValidationErrorIsStable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := contractRouter(nil, false, nil)
	recorder := contractRequest(router, http.MethodGet, "/api/v1/contests?page_size=101", "")
	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if got := decodeEnvelope(t, recorder)["msg"]; got != "invalid contest request" {
		t.Fatalf("message=%v", got)
	}
}
