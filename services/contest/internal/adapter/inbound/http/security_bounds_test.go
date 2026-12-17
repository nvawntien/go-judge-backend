package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
)

func TestContestRequestBoundPreservesEarlierCallerDeadline(t *testing.T) {
	gin.SetMode(gin.TestMode)
	deadline := time.Now().Add(2 * time.Second)
	base, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()
	engine := gin.New()
	engine.Use(boundRequest)
	engine.GET("/deadline", func(c *gin.Context) {
		got, ok := c.Request.Context().Deadline()
		if !ok {
			t.Error("bounded request has no deadline")
		} else if got.After(deadline) {
			t.Errorf("middleware extended caller deadline: got %s after %s", got, deadline)
		}
		c.Status(http.StatusNoContent)
	})
	request := httptest.NewRequest(http.MethodGet, "/deadline", nil).WithContext(base)
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status=%d", recorder.Code)
	}
}

func TestContestRequestBoundAddsTenSecondDeadlineWhenAbsent(t *testing.T) {
	gin.SetMode(gin.TestMode)
	engine := gin.New()
	engine.Use(boundRequest)
	engine.GET("/deadline", func(c *gin.Context) {
		got, ok := c.Request.Context().Deadline()
		if !ok {
			t.Error("request has no bounded deadline")
		} else {
			remaining := time.Until(got)
			if remaining <= 0 || remaining > 10*time.Second {
				t.Errorf("remaining deadline=%s, want (0,10s]", remaining)
			}
		}
		c.Status(http.StatusNoContent)
	})
	recorder := httptest.NewRecorder()
	engine.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/deadline", nil))
	if recorder.Code != http.StatusNoContent {
		t.Fatalf("status=%d", recorder.Code)
	}
}

func TestLegacyInternalErrorResponseMappingRemainsBadRequest(t *testing.T) {
	if got := response.GetHTTPStatus(response.CodeInternalError); got != http.StatusBadRequest {
		t.Fatalf("legacy CodeInternalError HTTP status=%d, want %d", got, http.StatusBadRequest)
	}
}
