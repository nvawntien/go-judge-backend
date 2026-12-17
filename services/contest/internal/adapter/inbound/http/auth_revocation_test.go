package http

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/middleware"
)

type contractLogoutStore struct {
	cutoff int64
	err    error
	userID string
	calls  int
}

func (s *contractLogoutStore) SetLogoutAllIAT(context.Context, string, int64) error { return nil }

func (s *contractLogoutStore) GetLogoutAllIAT(_ context.Context, userID string) (int64, error) {
	s.calls++
	s.userID = userID
	return s.cutoff, s.err
}

var _ auth.LogoutAllIATStore = (*contractLogoutStore)(nil)

func TestContestProtectedRouteUsesSharedSessionRevocationAndFailsClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const userID = "a0000000-0000-4000-8000-000000000002"
	path := "/api/v1/contests/" + contractContestID + "/registration"
	for _, test := range []struct {
		name       string
		store      *contractLogoutStore
		wantStatus int
		wantCode   float64
		wantMsg    string
	}{
		{
			name:       "revoked token is rejected",
			store:      &contractLogoutStore{cutoff: 100},
			wantStatus: http.StatusUnauthorized,
			wantCode:   40100,
			wantMsg:    "unauthorized: token has been invalidated",
		},
		{
			name:       "revocation dependency failure is unavailable to caller",
			store:      &contractLogoutStore{err: errors.New("session store unavailable sentinel")},
			wantStatus: http.StatusInternalServerError,
			wantCode:   50004,
			wantMsg:    "failed to validate session",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			router := NewRouter(Services{ProtectedReady: true}, middleware.NewAuthMiddleware(test.store), nil)
			request := httptest.NewRequest(http.MethodGet, path, nil)
			request.Header.Set("X-User-ID", userID)
			request.Header.Set("X-Role", "user")
			request.Header.Set("X-Token-Iat", "100")
			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)
			if recorder.Code != test.wantStatus {
				t.Fatalf("status=%d want=%d body=%s", recorder.Code, test.wantStatus, recorder.Body.String())
			}
			envelope := decodeEnvelope(t, recorder)
			if envelope["status"] != "error" || envelope["code"] != test.wantCode || envelope["msg"] != test.wantMsg {
				t.Fatalf("session envelope=%v want code=%v msg=%q", envelope, test.wantCode, test.wantMsg)
			}
			if test.store.calls != 1 || test.store.userID != userID {
				t.Fatalf("revocation store calls=%d user=%q", test.store.calls, test.store.userID)
			}
			if test.store.err != nil && containsAny(recorder.Body.String(), "unavailable sentinel") {
				t.Fatalf("internal dependency detail leaked: %s", recorder.Body.String())
			}
		})
	}
}
