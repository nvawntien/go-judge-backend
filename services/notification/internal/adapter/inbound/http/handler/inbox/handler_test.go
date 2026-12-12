package inbox_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go-judge-system/pkg/response"
	inboxhttp "go-judge-system/services/notification/internal/adapter/inbound/http/handler/inbox"
	"go-judge-system/services/notification/internal/adapter/inbound/http/trust"
	usecase "go-judge-system/services/notification/internal/application/usecase/inbox"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

func init() {
	gin.SetMode(gin.TestMode)
}

type fakeInboxStore struct {
	mu          sync.Mutex
	items       []entity.Item
	version     int64
	listCalls   int
	countCalls  int
	markCalls   int
	listErr     error
	countErr    error
	markErr     error
	overrideRes *entity.Snapshot
}

func (f *fakeInboxStore) visibleItems(actor auth.Actor) []entity.Item {
	out := make([]entity.Item, 0, len(f.items))
	for _, it := range f.items {
		if actor.Visible(it.RecipientID, string(it.Kind)) {
			out = append(out, it)
		}
	}
	return out
}

func (f *fakeInboxStore) ListOwned(_ context.Context, actor auth.Actor, page, limit int) (entity.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.listCalls++
	if f.listErr != nil {
		return entity.Snapshot{}, f.listErr
	}
	if f.overrideRes != nil {
		return *f.overrideRes, nil
	}
	visible := f.visibleItems(actor)
	var unread int64
	for _, it := range visible {
		if it.ReadAt == nil {
			unread++
		}
	}
	start := (page - 1) * limit
	paged := []entity.Item{}
	if start < len(visible) {
		end := start + limit
		if end > len(visible) {
			end = len(visible)
		}
		paged = append(paged, visible[start:end]...)
	}
	return entity.Snapshot{
		Items:       paged,
		Page:        page,
		Limit:       limit,
		Total:       int64(len(visible)),
		UnreadCount: unread,
		Version:     f.version,
	}, nil
}

func (f *fakeInboxStore) CountUnread(_ context.Context, actor auth.Actor) (entity.Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.countCalls++
	if f.countErr != nil {
		return entity.Snapshot{}, f.countErr
	}
	var unread int64
	for _, it := range f.visibleItems(actor) {
		if it.ReadAt == nil {
			unread++
		}
	}
	return entity.Snapshot{UnreadCount: unread, Version: f.version}, nil
}

func (f *fakeInboxStore) MarkReadOwned(_ context.Context, actor auth.Actor, id uuid.UUID) (entity.ReadState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.markCalls++
	if f.markErr != nil {
		return entity.ReadState{}, f.markErr
	}
	idx := -1
	for i := range f.items {
		if f.items[i].ID == id && actor.Visible(f.items[i].RecipientID, string(f.items[i].Kind)) {
			idx = i
			break
		}
	}
	if idx == -1 {
		return entity.ReadState{}, domain.ErrNotFound
	}
	if f.items[idx].ReadAt == nil {
		ts := time.Date(2026, 12, 6, 2, 1, 0, 0, time.UTC)
		f.items[idx].ReadAt = &ts
		f.version++
	}
	var unread int64
	for _, it := range f.visibleItems(actor) {
		if it.ReadAt == nil {
			unread++
		}
	}
	return entity.ReadState{
		ID:          id,
		ReadAt:      *f.items[idx].ReadAt,
		UnreadCount: unread,
		Version:     f.version,
	}, nil
}

func (f *fakeInboxStore) totalCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.listCalls + f.countCalls + f.markCalls
}

type testHarness struct {
	router      *gin.Engine
	store       *fakeInboxStore
	revocations *testkit.Revocations
	clock       *testkit.Clock
	gatewayURI  string
	gatewayLeaf *x509.Certificate
}

func newTestHarness(t *testing.T) *testHarness {
	t.Helper()
	uri, err := url.Parse("spiffe://astracode.invalid/gateway")
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{URIs: []*url.URL{uri}}
	now := time.Unix(200, 0).UTC()
	clock := testkit.NewClock(now)
	rev := new(testkit.Revocations)
	store := &fakeInboxStore{}
	svc := usecase.NewService(store, rev, clock)

	resolver := func(r *http.Request) trust.IngressVerifier {
		return trust.GatewayHeaders{
			Request:     r,
			GatewayURI:  uri.String(),
			Now:         clock.Now,
			Revocations: rev,
		}
	}

	router := gin.New()
	v1 := router.Group("/api/v1")
	v1.GET("/notifications", inboxhttp.NewListNotificationsHandler(svc, resolver).Handle)
	v1.GET("/notifications/unread-count", inboxhttp.NewGetUnreadCountHandler(svc, resolver).Handle)
	v1.PATCH("/notifications/:notification_id/read", inboxhttp.NewMarkReadHandler(svc, resolver).Handle)

	return &testHarness{
		router:      router,
		store:       store,
		revocations: rev,
		clock:       clock,
		gatewayURI:  uri.String(),
		gatewayLeaf: leaf,
	}
}

func (h *testHarness) newTrustedRequest(method, target, body string, actor auth.Actor) *http.Request {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-User-ID", actor.UserID.String())
	req.Header.Set("X-Role", string(actor.Role))
	req.Header.Set("X-Token-Iat", "100")
	req.Header.Set("X-Token-Exp", "1000")
	req.TLS = &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{h.gatewayLeaf}}}
	return req
}

func (h *testHarness) perform(req *http.Request) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.router.ServeHTTP(rec, req)
	return rec
}

func decodeJSONMap(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("invalid json response %q: %v", string(body), err)
	}
	return m
}

func assertErrorEnvelope(t *testing.T, rec *httptest.ResponseRecorder, wantStatus, wantCode int) {
	t.Helper()
	if rec.Code != wantStatus {
		t.Fatalf("HTTP status = %d, want %d; body=%s", rec.Code, wantStatus, rec.Body.String())
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
	m := decodeJSONMap(t, rec.Body.Bytes())
	if m["status"] != "error" {
		t.Fatalf("status = %v, want error", m["status"])
	}
	if code, ok := m["code"].(float64); !ok || int(code) != wantCode {
		t.Fatalf("code = %v, want %d", m["code"], wantCode)
	}
	if _, hasData := m["data"]; hasData {
		t.Fatalf("error envelope must omit data, got %v", m["data"])
	}
	if msg, ok := m["msg"].(string); !ok || msg == "" || len(msg) > 200 {
		t.Fatalf("invalid error msg = %v", m["msg"])
	}
}

func TestHandlersPositiveEnvelopesAndAllNotificationKinds(t *testing.T) {
	h := newTestHarness(t)
	owner := testkit.Actor()
	otherUser := uuid.MustParse("99999999-9999-4999-8999-999999999999")
	reviewID := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	decisionID := uuid.MustParse("33333333-3333-4333-8333-333333333333")
	contestID := uuid.MustParse("44444444-4444-4444-8444-444444444444")
	quizID := "55555555-5555-4555-8555-555555555555"

	t.Run("empty_inbox_and_unread_count", func(t *testing.T) {
		rec := h.perform(h.newTrustedRequest(http.MethodGet, "/api/v1/notifications", "", owner))
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected status/header: %d %q", rec.Code, rec.Header().Get("Cache-Control"))
		}
		m := decodeJSONMap(t, rec.Body.Bytes())
		if m["status"] != "success" || int(m["code"].(float64)) != response.CodeSuccess {
			t.Fatalf("unexpected envelope: %v", m)
		}
		data := m["data"].(map[string]any)
		items := data["items"].([]any)
		if len(items) != 0 || data["total"].(float64) != 0 || data["total_pages"].(float64) != 0 || data["version"] != "0" || data["unread_count"].(float64) != 0 || data["page"].(float64) != 1 || data["limit"].(float64) != 20 {
			t.Fatalf("unexpected empty inbox data: %v", data)
		}

		cntRec := h.perform(h.newTrustedRequest(http.MethodGet, "/api/v1/notifications/unread-count", "", owner))
		if cntRec.Code != http.StatusOK || cntRec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected unread-count status/header: %d", cntRec.Code)
		}
		cntData := decodeJSONMap(t, cntRec.Body.Bytes())["data"].(map[string]any)
		if cntData["unread_count"].(float64) != 0 || cntData["version"] != "0" {
			t.Fatalf("unexpected empty unread-count data: %v", cntData)
		}
	})

	occurred := time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC)
	created := time.Date(2026, 12, 6, 2, 0, 1, 0, time.UTC)
	startsAt := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	readAt := time.Date(2026, 12, 6, 2, 5, 0, 0, time.UTC)

	rejectedID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	digestID := uuid.MustParse("66666666-6666-4666-8666-666666666666")
	precheckID := uuid.MustParse("77777777-7777-4777-8777-777777777777")
	contestItemID := uuid.MustParse("88888888-8888-4888-8888-888888888888")
	approvedID := uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	changesID := uuid.MustParse("bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb")
	foreignID := uuid.MustParse("cccccccc-cccc-4ccc-8ccc-cccccccccccc")

	h.store.version = math.MaxInt64
	h.store.items = []entity.Item{
		{
			ID:          rejectedID,
			RecipientID: owner.UserID,
			Kind:        entity.ModerationRejected,
			Reference:   entity.Reference{ContentKind: "problem", Subject: "9223372036854775807", ReviewID: reviewID, DecisionID: decisionID, ReasonCategory: "quality"},
			OccurredAt:  occurred,
			CreatedAt:   created,
		},
		{
			ID:          digestID,
			RecipientID: owner.UserID,
			Kind:        entity.ModeratorDigest,
			Reference:   entity.Reference{BatchDate: "2026-12-06", ProblemCount: 4, QuizCount: 2},
			OccurredAt:  occurred,
			CreatedAt:   created,
		},
		{
			ID:          precheckID,
			RecipientID: owner.UserID,
			Kind:        entity.PrecheckFailed,
			Reference:   entity.Reference{ContentKind: "problem", Subject: "1001", ReviewID: reviewID},
			OccurredAt:  occurred,
			CreatedAt:   created,
		},
		{
			ID:          contestItemID,
			RecipientID: owner.UserID,
			Kind:        entity.ContestStartingSoon,
			Reference:   entity.Reference{ContestID: contestID, ScheduleRevision: 9, StartsAt: startsAt},
			OccurredAt:  occurred,
			CreatedAt:   created,
		},
		{
			ID:          approvedID,
			RecipientID: owner.UserID,
			Kind:        entity.ModerationApproved,
			Reference:   entity.Reference{ContentKind: "quiz", Subject: quizID, ReviewID: reviewID, DecisionID: decisionID},
			OccurredAt:  occurred,
			CreatedAt:   created,
			ReadAt:      &readAt,
		},
		{
			ID:          changesID,
			RecipientID: owner.UserID,
			Kind:        entity.ModerationChangesRequested,
			Reference:   entity.Reference{ContentKind: "problem", Subject: "42", ReviewID: reviewID, DecisionID: decisionID},
			OccurredAt:  occurred,
			CreatedAt:   created,
		},
		{
			ID:          foreignID,
			RecipientID: otherUser,
			Kind:        entity.PrecheckFailed,
			Reference:   entity.Reference{ContentKind: "problem", Subject: "77", ReviewID: reviewID},
			OccurredAt:  occurred,
			CreatedAt:   created,
		},
	}

	t.Run("user_excludes_digest_and_preserves_exact_subject_and_version_strings", func(t *testing.T) {
		rec := h.perform(h.newTrustedRequest(http.MethodGet, "/api/v1/notifications?page=1&limit=10", "", owner))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
		}
		data := decodeJSONMap(t, rec.Body.Bytes())["data"].(map[string]any)
		if data["version"] != "9223372036854775807" || data["total"].(float64) != 5 || data["total_pages"].(float64) != 1 || data["unread_count"].(float64) != 4 {
			t.Fatalf("unexpected snapshot metadata: %v", data)
		}
		items := data["items"].([]any)
		if len(items) != 5 {
			t.Fatalf("len(items) = %d, want 5", len(items))
		}
		first := items[0].(map[string]any)
		firstRef := first["reference"].(map[string]any)
		if firstRef["subject"] != "9223372036854775807" || first["reason_category"] != "quality" {
			t.Fatalf("unexpected first item: %v", first)
		}
		if _, exists := first["read_at"]; !exists || first["read_at"] != nil {
			t.Fatalf("read_at must be present as null, got %v", first["read_at"])
		}
		precheck := items[1].(map[string]any)
		precheckRef := precheck["reference"].(map[string]any)
		if _, hasDecision := precheckRef["decision_id"]; hasDecision {
			t.Fatalf("precheck_failed must omit decision_id, got %v", precheckRef)
		}
		if _, hasReason := precheck["reason_category"]; hasReason {
			t.Fatalf("precheck_failed must omit reason_category")
		}
		contestRef := items[2].(map[string]any)["reference"].(map[string]any)
		if contestRef["schedule_revision"] != "9" || contestRef["starts_at"] != "2026-12-06T03:00:00Z" {
			t.Fatalf("unexpected contest ref: %v", contestRef)
		}
	})

	t.Run("moderator_includes_own_digest_only", func(t *testing.T) {
		mod := owner
		mod.Role = auth.Moderator
		rec := h.perform(h.newTrustedRequest(http.MethodGet, "/api/v1/notifications?limit=100", "", mod))
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body=%s", rec.Code, rec.Body.String())
		}
		data := decodeJSONMap(t, rec.Body.Bytes())["data"].(map[string]any)
		if data["total"].(float64) != 6 || data["unread_count"].(float64) != 5 {
			t.Fatalf("unexpected moderator snapshot: %v", data)
		}
		digestRef := data["items"].([]any)[1].(map[string]any)["reference"].(map[string]any)
		if digestRef["local_date"] != "2026-12-06" || digestRef["problem_count"].(float64) != 4 || digestRef["quiz_count"].(float64) != 2 {
			t.Fatalf("unexpected digest ref: %v", digestRef)
		}
	})

	t.Run("mark_read_and_idempotent_retry", func(t *testing.T) {
		h.store.version = 1
		path := "/api/v1/notifications/" + rejectedID.String() + "/read"
		rec1 := h.perform(h.newTrustedRequest(http.MethodPatch, path, `{"is_read":true}`, owner))
		if rec1.Code != http.StatusOK || rec1.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected mark read response: %d %s", rec1.Code, rec1.Body.String())
		}
		d1 := decodeJSONMap(t, rec1.Body.Bytes())["data"].(map[string]any)
		if d1["id"] != rejectedID.String() || d1["read_at"] != "2026-12-06T02:01:00Z" || d1["version"] != "2" || d1["unread_count"].(float64) != 3 {
			t.Fatalf("unexpected first mark read data: %v", d1)
		}

		rec2 := h.perform(h.newTrustedRequest(http.MethodPatch, path, " \t\r\n"+`{ "is_read" : true }`+"\n\r\t ", owner))
		if rec2.Code != http.StatusOK {
			t.Fatalf("retry status = %d, body=%s", rec2.Code, rec2.Body.String())
		}
		d2 := decodeJSONMap(t, rec2.Body.Bytes())["data"].(map[string]any)
		if d2["read_at"] != d1["read_at"] || d2["version"] != "2" || d2["unread_count"].(float64) != 3 {
			t.Fatalf("unexpected retry mark read data: %v", d2)
		}
	})

	t.Run("pagination_boundaries_exact_maxint64_and_concurrent_mark_read", func(t *testing.T) {
		// Page 2 of limit 2 when user has 5 visible items -> total_pages=3, 2 items.
		h.store.version = math.MaxInt64
		recPage2 := h.perform(h.newTrustedRequest(http.MethodGet, "/api/v1/notifications?page=2&limit=2", "", owner))
		if recPage2.Code != http.StatusOK {
			t.Fatalf("page2 status = %d, body=%s", recPage2.Code, recPage2.Body.String())
		}
		p2 := decodeJSONMap(t, recPage2.Body.Bytes())["data"].(map[string]any)
		if p2["page"].(float64) != 2 || p2["limit"].(float64) != 2 || p2["total"].(float64) != 5 || p2["total_pages"].(float64) != 3 || len(p2["items"].([]any)) != 2 {
			t.Fatalf("unexpected page2 metadata: %v", p2)
		}

		// Out-of-range page beyond total_pages returns empty slice and coherent totals.
		recBeyond := h.perform(h.newTrustedRequest(http.MethodGet, "/api/v1/notifications?page=10&limit=20", "", owner))
		if recBeyond.Code != http.StatusOK {
			t.Fatalf("beyond page status = %d, body=%s", recBeyond.Code, recBeyond.Body.String())
		}
		pb := decodeJSONMap(t, recBeyond.Body.Bytes())["data"].(map[string]any)
		if len(pb["items"].([]any)) != 0 || pb["total"].(float64) != 5 || pb["total_pages"].(float64) != 1 {
			t.Fatalf("unexpected beyond page data: %v", pb)
		}

		// UnreadCount preserves exact maxInt64 decimal version string in raw JSON.
		recCnt := h.perform(h.newTrustedRequest(http.MethodGet, "/api/v1/notifications/unread-count", "", owner))
		if recCnt.Code != http.StatusOK || !strings.Contains(recCnt.Body.String(), `"version":"9223372036854775807"`) {
			t.Fatalf("unread-count maxInt64 mismatch: %d %s", recCnt.Code, recCnt.Body.String())
		}

		// Concurrent mark-read on same unread item preserves first read_at and bumps version once (API-04).
		h.store.version = 10
		path := "/api/v1/notifications/" + precheckID.String() + "/read"
		const workers = 6
		results := make([]*httptest.ResponseRecorder, workers)
		var wg sync.WaitGroup
		wg.Add(workers)
		for i := 0; i < workers; i++ {
			go func(idx int) {
				defer wg.Done()
				results[idx] = h.perform(h.newTrustedRequest(http.MethodPatch, path, `{"is_read":true}`, owner))
			}(i)
		}
		wg.Wait()
		for i, rec := range results {
			if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("worker %d failed: %d %s", i, rec.Code, rec.Body.String())
			}
			d := decodeJSONMap(t, rec.Body.Bytes())["data"].(map[string]any)
			if d["read_at"] != "2026-12-06T02:01:00Z" || d["version"] != "11" || d["unread_count"].(float64) != 2 {
				t.Fatalf("worker %d unexpected concurrent read result: %v", i, d)
			}
		}

		// Moderator can mark own moderator_digest read (Admin/Moderator allowed).
		mod := owner
		mod.Role = auth.Moderator
		recModDigest := h.perform(h.newTrustedRequest(http.MethodPatch, "/api/v1/notifications/"+digestID.String()+"/read", `{"is_read":true}`, mod))
		if recModDigest.Code != http.StatusOK {
			t.Fatalf("moderator own digest status = %d, body=%s", recModDigest.Code, recModDigest.Body.String())
		}
		md := decodeJSONMap(t, recModDigest.Body.Bytes())["data"].(map[string]any)
		if md["version"] != "12" || md["unread_count"].(float64) != 2 {
			t.Fatalf("moderator own digest data mismatch: %v", md)
		}
	})
}

func TestHandlersAuthVisibilityAndStrictParsing(t *testing.T) {
	actor := testkit.Actor()
	validID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	foreignID := uuid.MustParse("99999999-9999-4999-8999-999999999999")
	digestID := uuid.MustParse("66666666-6666-4666-8666-666666666666")
	missingID := uuid.MustParse("77777777-7777-4777-8777-777777777777")

	t.Run("anonymous_spoofed_expired_revoked_unsupported_role_and_unavailable_revocations", func(t *testing.T) {
		h := newTestHarness(t)

		// Anonymous / no TLS / forged X-User headers
		spoofed := httptest.NewRequest(http.MethodGet, "/api/v1/notifications", nil)
		spoofed.Header.Set("X-User-ID", actor.UserID.String())
		spoofed.Header.Set("X-Role", "user")
		spoofed.Header.Set("X-Token-Iat", "100")
		spoofed.Header.Set("X-Token-Exp", "1000")
		spoofed.Header.Set("X-Forwarded-Client-Cert", "forged")
		assertErrorEnvelope(t, h.perform(spoofed), http.StatusUnauthorized, response.CodeUnauthorized)

		// Missing X-Token-Exp or X-User-ID even over trusted TLS -> 401/40100
		missingExp := h.newTrustedRequest(http.MethodGet, "/api/v1/notifications", "", actor)
		missingExp.Header.Del("X-Token-Exp")
		assertErrorEnvelope(t, h.perform(missingExp), http.StatusUnauthorized, response.CodeUnauthorized)

		missingUser := h.newTrustedRequest(http.MethodGet, "/api/v1/notifications/unread-count", "", actor)
		missingUser.Header.Del("X-User-ID")
		assertErrorEnvelope(t, h.perform(missingUser), http.StatusUnauthorized, response.CodeUnauthorized)

		// Expired
		expired := h.newTrustedRequest(http.MethodGet, "/api/v1/notifications/unread-count", "", actor)
		expired.Header.Set("X-Token-Exp", "200")
		assertErrorEnvelope(t, h.perform(expired), http.StatusUnauthorized, response.CodeUnauthorized)

		// Unsupported role
		badRole := h.newTrustedRequest(http.MethodPatch, "/api/v1/notifications/"+validID.String()+"/read", `{"is_read":true}`, actor)
		badRole.Header.Set("X-Role", "contributor")
		assertErrorEnvelope(t, h.perform(badRole), http.StatusForbidden, response.CodeForbidden)

		// Revoked logout-all
		h.revocations.Set(100, false)
		revoked := h.newTrustedRequest(http.MethodGet, "/api/v1/notifications", "", actor)
		assertErrorEnvelope(t, h.perform(revoked), http.StatusUnauthorized, response.CodeUnauthorized)

		// Unavailable revocation store
		h.revocations.Set(0, true)
		unavail := h.newTrustedRequest(http.MethodGet, "/api/v1/notifications/unread-count", "", actor)
		assertErrorEnvelope(t, h.perform(unavail), http.StatusServiceUnavailable, response.CodeServiceUnavailable)

		if h.store.totalCalls() != 0 {
			t.Fatalf("store called %d times on rejected auth", h.store.totalCalls())
		}
	})

	t.Run("strict_query_uuid_and_body_validation_never_hits_store", func(t *testing.T) {
		h := newTestHarness(t)

		badListTargets := []struct {
			target string
			body   string
		}{
			{"/api/v1/notifications?page=0", ""},
			{"/api/v1/notifications?page=01", ""},
			{"/api/v1/notifications?limit=0", ""},
			{"/api/v1/notifications?limit=101", ""},
			{"/api/v1/notifications?page=", ""},
			{"/api/v1/notifications?limit=", ""},
			{"/api/v1/notifications?page=1&page=2", ""},
			{"/api/v1/notifications?user_id=" + actor.UserID.String(), ""},
			{"/api/v1/notifications?page=abc", ""},
			{"/api/v1/notifications?page=1;limit=2", ""},
			{"/api/v1/notifications?page=%zz", ""},
			{"/api/v1/notifications?=1", ""},
			{"/api/v1/notifications?page", ""},
			{"/api/v1/notifications?page=9223372036854775808", ""},
			{"/api/v1/notifications?page=461168601842738792&limit=20", ""},
			{"/api/v1/notifications", `{"user_id":"` + actor.UserID.String() + `"}`},
			{"/api/v1/notifications/unread-count?user_id=" + actor.UserID.String(), ""},
			{"/api/v1/notifications/unread-count?page=1", ""},
			{"/api/v1/notifications/unread-count", `{"is_read":true}`},
		}
		for _, tc := range badListTargets {
			rec := h.perform(h.newTrustedRequest(http.MethodGet, tc.target, tc.body, actor))
			assertErrorEnvelope(t, rec, http.StatusBadRequest, response.CodeBadRequest)
		}

		// Chunked GET body (ContentLength = -1) must still be rejected with 400/40000.
		chunkedGet := h.newTrustedRequest(http.MethodGet, "/api/v1/notifications", "{}", actor)
		chunkedGet.ContentLength = -1
		assertErrorEnvelope(t, h.perform(chunkedGet), http.StatusBadRequest, response.CodeBadRequest)

		// Malformed / non-canonical / nil UUIDs -> 400/40002
		for _, badID := range []string{
			"not-a-uuid",
			"11111111-1111-4111-8111-11111111111A",
			"11111111111141118111111111111111",
			"00000000-0000-0000-0000-000000000000",
		} {
			rec := h.perform(h.newTrustedRequest(http.MethodPatch, "/api/v1/notifications/"+badID+"/read", `{"is_read":true}`, actor))
			assertErrorEnvelope(t, rec, http.StatusBadRequest, response.CodeInvalidID)
		}

		// Unexpected query on PATCH -> 400/40000
		recQuery := h.perform(h.newTrustedRequest(http.MethodPatch, "/api/v1/notifications/"+validID.String()+"/read?user_id="+actor.UserID.String(), `{"is_read":true}`, actor))
		assertErrorEnvelope(t, recQuery, http.StatusBadRequest, response.CodeBadRequest)

		// Malformed / disallowed read bodies -> 400/40001
		for _, badBody := range []string{
			"",
			"null",
			"[]",
			"{}",
			`{"is_read":false}`,
			`{"is_read":null}`,
			`{"is_read":"true"}`,
			`{"is_read":1}`,
			`{"IS_READ":true}`,
			`{"is_read":true,"user_id":"22222222-2222-4222-8222-222222222222"}`,
			`{"is_read":true,"is_read":true}`,
			`{"is_read":true} trailing`,
			`{"is_read":true}{}`,
			`{"is_read":true,}`,
			"\v" + `{"is_read":true}`,
			`{"is_read":true}` + "\f",
			"\u00a0" + `{"is_read":true}`,
			`{"is_read":true}` + "\u0085",
			"\u2003" + `{"is_read":true}` + "\u2003",
			strings.Repeat(" ", 4097) + `{"is_read":true}`,
		} {
			rec := h.perform(h.newTrustedRequest(http.MethodPatch, "/api/v1/notifications/"+validID.String()+"/read", badBody, actor))
			assertErrorEnvelope(t, rec, http.StatusBadRequest, response.CodeParamInvalid)
		}

		if h.store.totalCalls() != 0 {
			t.Fatalf("store called %d times on invalid request parameters/body", h.store.totalCalls())
		}
	})

	t.Run("identical_404_for_missing_foreign_and_hidden_even_for_staff", func(t *testing.T) {
		h := newTestHarness(t)
		otherUser := uuid.MustParse("22222222-2222-4222-8222-222222222222")
		h.store.items = []entity.Item{
			{
				ID:          foreignID,
				RecipientID: otherUser,
				Kind:        entity.PrecheckFailed,
				Reference:   entity.Reference{ContentKind: "problem", Subject: "1", ReviewID: validID},
				OccurredAt:  time.Unix(100, 0).UTC(),
				CreatedAt:   time.Unix(100, 0).UTC(),
			},
			{
				ID:          digestID,
				RecipientID: actor.UserID,
				Kind:        entity.ModeratorDigest,
				Reference:   entity.Reference{BatchDate: "2026-12-06", ProblemCount: 1, QuizCount: 0},
				OccurredAt:  time.Unix(100, 0).UTC(),
				CreatedAt:   time.Unix(100, 0).UTC(),
			},
		}

		// User targeting missing, foreign, and role-hidden digest all get identical 404/40400.
		recMissing := h.perform(h.newTrustedRequest(http.MethodPatch, "/api/v1/notifications/"+missingID.String()+"/read", `{"is_read":true}`, actor))
		recForeign := h.perform(h.newTrustedRequest(http.MethodPatch, "/api/v1/notifications/"+foreignID.String()+"/read", `{"is_read":true}`, actor))
		recHidden := h.perform(h.newTrustedRequest(http.MethodPatch, "/api/v1/notifications/"+digestID.String()+"/read", `{"is_read":true}`, actor))
		assertErrorEnvelope(t, recMissing, http.StatusNotFound, response.CodeNotFound)
		assertErrorEnvelope(t, recForeign, http.StatusNotFound, response.CodeNotFound)
		assertErrorEnvelope(t, recHidden, http.StatusNotFound, response.CodeNotFound)
		if recMissing.Body.String() != recForeign.Body.String() || recForeign.Body.String() != recHidden.Body.String() {
			t.Fatalf("404 bodies differ: missing=%s foreign=%s hidden=%s", recMissing.Body.String(), recForeign.Body.String(), recHidden.Body.String())
		}

		// Admin/Moderator still cannot mark another user's notification read (no staff override).
		admin := actor
		admin.Role = auth.Admin
		recAdminForeign := h.perform(h.newTrustedRequest(http.MethodPatch, "/api/v1/notifications/"+foreignID.String()+"/read", `{"is_read":true}`, admin))
		assertErrorEnvelope(t, recAdminForeign, http.StatusNotFound, response.CodeNotFound)

		mod := actor
		mod.Role = auth.Moderator
		recModForeign := h.perform(h.newTrustedRequest(http.MethodPatch, "/api/v1/notifications/"+foreignID.String()+"/read", `{"is_read":true}`, mod))
		assertErrorEnvelope(t, recModForeign, http.StatusNotFound, response.CodeNotFound)
		if recAdminForeign.Body.String() != recMissing.Body.String() || recModForeign.Body.String() != recMissing.Body.String() {
			t.Fatalf("staff 404 body differs from missing 404: admin=%s mod=%s missing=%s", recAdminForeign.Body.String(), recModForeign.Body.String(), recMissing.Body.String())
		}
	})

	t.Run("safe_503_and_500_without_leaking_internals_or_50001", func(t *testing.T) {
		h := newTestHarness(t)

		h.store.listErr = domain.ErrUnavailable
		assertErrorEnvelope(t, h.perform(h.newTrustedRequest(http.MethodGet, "/api/v1/notifications", "", actor)), http.StatusServiceUnavailable, response.CodeServiceUnavailable)

		h.store.listErr = nil
		h.store.countErr = errors.New("pq: secret internal sql detail X-Token-Exp")
		rec500 := h.perform(h.newTrustedRequest(http.MethodGet, "/api/v1/notifications/unread-count", "", actor))
		assertErrorEnvelope(t, rec500, http.StatusInternalServerError, response.CodeInternalServer)
		if strings.Contains(rec500.Body.String(), "secret") || strings.Contains(rec500.Body.String(), "50001") {
			t.Fatalf("unsafe 500 body: %s", rec500.Body.String())
		}

		h.store.markErr = domain.ErrUnavailable
		assertErrorEnvelope(t, h.perform(h.newTrustedRequest(http.MethodPatch, "/api/v1/notifications/"+validID.String()+"/read", `{"is_read":true}`, actor)), http.StatusServiceUnavailable, response.CodeServiceUnavailable)

		h.store.markErr = errors.New("SELECT * FROM inbox_items WHERE recipient_id = 'secret'")
		recMark500 := h.perform(h.newTrustedRequest(http.MethodPatch, "/api/v1/notifications/"+validID.String()+"/read", `{"is_read":true}`, actor))
		assertErrorEnvelope(t, recMark500, http.StatusInternalServerError, response.CodeInternalServer)
		if strings.Contains(recMark500.Body.String(), "SELECT") || strings.Contains(recMark500.Body.String(), "secret") {
			t.Fatalf("unsafe patch 500 body: %s", recMark500.Body.String())
		}

		// Nil handler and nil usecase fail closed cleanly without panicking.
		nilRouter := gin.New()
		var nilList *inboxhttp.ListNotificationsHandler
		var nilCount *inboxhttp.GetUnreadCountHandler
		var nilMark *inboxhttp.MarkReadHandler
		nilRouter.GET("/nil-list", nilList.Handle)
		nilRouter.GET("/nil-count", nilCount.Handle)
		nilRouter.PATCH("/nil-mark/:notification_id/read", nilMark.Handle)
		nilRouter.GET("/no-uc", inboxhttp.NewListNotificationsHandler(nil, func(r *http.Request) trust.IngressVerifier {
			return trust.GatewayHeaders{Request: r, GatewayURI: h.gatewayURI, Now: h.clock.Now, Revocations: h.revocations}
		}).Handle)

		for _, tc := range []struct {
			method string
			path   string
		}{
			{http.MethodGet, "/nil-list"},
			{http.MethodGet, "/nil-count"},
			{http.MethodPatch, "/nil-mark/" + validID.String() + "/read"},
			{http.MethodGet, "/no-uc"},
		} {
			rec := httptest.NewRecorder()
			nilRouter.ServeHTTP(rec, h.newTrustedRequest(tc.method, tc.path, "", actor))
			assertErrorEnvelope(t, rec, http.StatusServiceUnavailable, response.CodeServiceUnavailable)
		}
	})
}
