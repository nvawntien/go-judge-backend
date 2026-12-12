package container

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"gorm.io/gorm"
)

func TestPrimaryCommunityModerationRequiresOwningPool(t *testing.T) {
	handler, err := ProvidePrimaryCommunityModerationHandler(nil)
	if handler != nil || !errors.Is(err, reviewlifecycle.ErrUnavailable) {
		t.Fatalf("missing primary: handler=%v err=%v", handler, err)
	}
}

// SQLmock proves composition and failure boundaries, not database acceptance.
func TestPrimaryCommunityModerationCanonicalLookupFailsClosed(t *testing.T) {
	gin.SetMode(gin.TestMode)
	const reviewID = "a1000000-0000-4000-8000-000000000001"
	for _, tc := range []struct {
		name   string
		actor  bool
		lookup error
		status int
	}{
		{"guest", false, nil, http.StatusUnauthorized},
		{"missing current review", true, sql.ErrNoRows, http.StatusNotFound},
		{"primary unavailable", true, errors.New("PRIVATE DRIVER DETAILS"), http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			primary, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = primary.Close() })
			handler, err := ProvidePrimaryCommunityModerationHandler(&gorm.DB{Config: &gorm.Config{ConnPool: primary}})
			if err != nil {
				t.Fatal(err)
			}
			if tc.actor {
				mock.ExpectQuery(`SELECT r\.id::text,r\.content_id::text,r\.revision_id::text,r\.kind,`).
					WithArgs(reviewID).WillReturnError(tc.lookup)
			}
			router := gin.New()
			if tc.actor {
				router.Use(func(c *gin.Context) {
					auth.SetClaims(c, auth.Claims{UserID: "a1000000-0000-4000-8000-000000000002", Role: rbac.RoleModerator})
					c.Next()
				})
			}
			router.POST("/reviews/:review_id/claim", handler.Claim)
			response := httptest.NewRecorder()
			body := strings.NewReader(`{"command_id":"a1000000-0000-4000-8000-000000000003"}`)
			router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/reviews/"+reviewID+"/claim", body))
			var envelope map[string]any
			if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
				t.Fatal(err)
			}
			if response.Code != tc.status || response.Header().Get("Cache-Control") != "no-store" || envelope["data"] != nil || strings.Contains(response.Body.String(), "PRIVATE") {
				t.Fatalf("unsafe failure: status=%d body=%s", response.Code, response.Body.String())
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
