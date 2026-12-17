package http

import (
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"net/http/httptest"
	"testing"
)

func TestRouterCompletionObservesRecoveredPanic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	core, entries := observer.New(zap.InfoLevel)
	log := zap.New(core)
	router := NewRouter(nil, nil, nil, nil, log)
	router.engine.GET("/panic", func(c *gin.Context) { panic("SENSITIVE_SENTINEL") })
	writer := httptest.NewRecorder()
	router.engine.ServeHTTP(writer, httptest.NewRequest("GET", "/panic", nil))
	if writer.Code != 500 {
		t.Fatalf("status %d", writer.Code)
	}
	records := entries.All()
	if len(records) != 1 {
		t.Fatalf("records %d", len(records))
	}
	fields := records[0].ContextMap()
	if fields["event"] != "http.request.completed" || fields["outcome"] != "panic" || fields["http_status"] != int64(500) {
		t.Fatalf("completion fields %v", fields)
	}
}
