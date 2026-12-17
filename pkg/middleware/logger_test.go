package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
)

func diagnosticRouter(t *testing.T) (*gin.Engine, func() []map[string]any) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	file := filepath.Join(t.TempDir(), "requests.jsonl")
	log := logger.NewLogger(config.LoggerConfig{Service: "auth-service", Version: "dev", Environment: "local", Filename: file}, "release")
	router := gin.New()
	router.Use(NewRequestMetadataMiddleware(), UnifiedLogger(log), Recovery(log))
	return router, func() []map[string]any {
		data, err := os.ReadFile(file)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			t.Fatal(err)
		}
		var records []map[string]any
		for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			if line == "" {
				continue
			}
			var record map[string]any
			if err := json.Unmarshal([]byte(line), &record); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(line), "SENSITIVE_SENTINEL") || strings.Contains(string(line), `\u001b`) {
				t.Fatalf("unsafe record %s", line)
			}
			records = append(records, record)
		}
		return records
	}
}

func TestHTTPCompletionOutcomesAndWireSemantics(t *testing.T) {
	tests := []struct {
		name           string
		handler        gin.HandlerFunc
		status, code   int
		outcome, level string
	}{
		{"success", func(c *gin.Context) { response.Success(c, response.CodeCreated, gin.H{"ok": true}) }, 201, response.CodeCreated, "success", "info"},
		{"validation", func(c *gin.Context) { response.Error(c, response.CodeBadRequest, "SENSITIVE_SENTINEL") }, 400, response.CodeBadRequest, "rejected", "info"},
		{"throttled", func(c *gin.Context) { response.Error(c, response.CodeRateLimitExceeded, "retry") }, 429, response.CodeRateLimitExceeded, "throttled", "warn"},
		{"internal legacy status", func(c *gin.Context) {
			response.HandleError(c, response.NewAppError(response.CodeInternalError, "safe", errors.New("SENSITIVE_SENTINEL")))
		}, 400, response.CodeInternalError, "platform_failure", "error"},
		{"raw failure", func(c *gin.Context) { c.Error(errors.New("SENSITIVE_SENTINEL")); c.Status(503) }, 503, 0, "platform_failure", "error"},
		{"panic before commit", func(c *gin.Context) { panic("SENSITIVE_SENTINEL") }, 500, response.CodeInternalServer, "panic", "error"},
		{"panic after commit", func(c *gin.Context) {
			response.Success(c, response.CodeSuccess, "body")
			c.Writer.Flush()
			panic("SENSITIVE_SENTINEL")
		}, 200, response.CodeSuccess, "panic", "error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, read := diagnosticRouter(t)
			router.GET("/items/:id", tt.handler)
			req := httptest.NewRequest("GET", "/items/SENSITIVE_SENTINEL?token=SENSITIVE_SENTINEL", nil)
			req.Header.Set("Authorization", "SENSITIVE_SENTINEL")
			req.Header.Set("Cookie", "session=SENSITIVE_SENTINEL")
			req.Header.Set("X-User-ID", "SENSITIVE_SENTINEL")
			writer := httptest.NewRecorder()
			router.ServeHTTP(writer, req)
			if writer.Code != tt.status {
				t.Fatalf("wire status %d", writer.Code)
			}
			records := read()
			if len(records) != 1 {
				t.Fatalf("records %v", records)
			}
			record := records[0]
			for key, want := range map[string]any{"event": "http.request.completed", "http_route": "/items/:id", "http_status": float64(tt.status), "outcome": tt.outcome, "level": tt.level, "response_bytes": float64(writer.Body.Len())} {
				if record[key] != want {
					t.Fatalf("%s = %v, want %v", key, record[key], want)
				}
			}
			if tt.code != 0 && record["app_code"] != float64(tt.code) {
				t.Fatalf("application code %v", record)
			}
			if _, ok := record["duration_ms"].(float64); !ok {
				t.Fatal("duration missing")
			}
			if tt.code != 0 {
				var body map[string]any
				if err := json.Unmarshal(writer.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if body["code"] != float64(tt.code) {
					t.Fatalf("response shape %v", body)
				}
			}
		})
	}
}

func TestHTTPAuthorizationRejectionsAndUnmatchedRoute(t *testing.T) {
	router, read := diagnosticRouter(t)
	router.GET("/protected", NewAuthMiddleware(middlewareIATStore{}), RequireRole(rbac.RoleAdmin), func(c *gin.Context) { c.Status(204) })
	for _, authenticated := range []bool{false, true} {
		req := httptest.NewRequest("GET", "/protected", nil)
		if authenticated {
			req.Header.Set("X-User-ID", "user")
			req.Header.Set("X-Role", "user")
			req.Header.Set("X-Token-Iat", "101")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		want := 401
		if authenticated {
			want = 403
		}
		if w.Code != want {
			t.Fatalf("status %d", w.Code)
		}
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("GET", "/SENSITIVE_SENTINEL", nil))
	records := read()
	if len(records) != 3 {
		t.Fatalf("record count %d", len(records))
	}
	if records[2]["response_bytes"] != float64(w.Body.Len()) || w.Body.String() != "404 page not found" || w.Header().Get("Content-Type") != gin.MIMEPlain {
		t.Fatalf("unmatched wire mismatch %v %v", records[2], w)
	}
	if records[2]["http_route"] != "unmatched" || records[2]["http_status"] != float64(404) {
		t.Fatal(records[2])
	}
}

func TestProbeSuccessSuppressionAndBoundedFailures(t *testing.T) {
	router, read := diagnosticRouter(t)
	status := 200
	router.GET("/health", func(c *gin.Context) { c.Status(status) })
	for i := 0; i < 3; i++ {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/health", nil))
	}
	if len(read()) != 0 {
		t.Fatal("successful health logged")
	}
	status = 503
	for i := 0; i < 20; i++ {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/health", nil))
	}
	records := read()
	if len(records) != 1 || records[0]["level"] != "error" {
		t.Fatalf("probe failures %v", records)
	}
}

func TestStreamFlushingAndCancellationCompletion(t *testing.T) {
	router, read := diagnosticRouter(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	router.GET("/stream", func(c *gin.Context) {
		metadata := response.Metadata(c)
		metadata.Stream = true
		c.Header("Content-Type", "text/event-stream")
		c.Writer.WriteString(": heartbeat\n\n")
		c.Writer.Flush()
		cancel()
		<-c.Request.Context().Done()
		metadata.StreamOutcome = "cancelled"
	})
	writer := httptest.NewRecorder()
	router.ServeHTTP(writer, httptest.NewRequest("GET", "/stream", nil).WithContext(ctx))
	if !writer.Flushed || writer.Body.String() != ": heartbeat\n\n" {
		t.Fatal("stream writer changed")
	}
	records := read()
	if len(records) != 1 {
		t.Fatal(records)
	}
	if records[0]["event"] != "sse.connection.closed" || records[0]["outcome"] != "cancelled" {
		t.Fatal(records[0])
	}
}
