package middleware

import (
	"context"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/response"
	"go.uber.org/zap"
	"net/http/httptest"
	"testing"
	"time"
)

func TestActualHTTPMetricsCompletionPanicAndSSE(t *testing.T) {
	registry := metrics.New("submission-service")
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(UnifiedLogger(zap.NewNop(), registry), Recovery(zap.NewNop()))
	router.GET("/ok", func(c *gin.Context) { c.Status(200) })
	router.GET("/legacy", func(c *gin.Context) { response.Error(c, response.CodeInternalError, "fixed") })
	router.GET("/panic", func(c *gin.Context) { panic("SHORT_PANIC_SENTINEL") })
	router.GET("/committed", func(c *gin.Context) { c.String(202, "kept"); panic("SHORT_PANIC_SENTINEL") })
	router.GET("/health", func(c *gin.Context) { c.Status(200) })
	router.GET("/rejected", func(c *gin.Context) { c.AbortWithStatus(403) })
	router.GET("/error", func(c *gin.Context) { c.Error(errors.New("SHORT_ERROR_SENTINEL")); c.Status(500) })
	router.GET("/stream", func(c *gin.Context) {
		response.Metadata(c).Stream = true
		c.Status(200)
		c.Writer.Flush()
		response.StreamEstablished(c)
		<-c.Request.Context().Done()
		response.Metadata(c).StreamOutcome = "cancelled"
	})
	for _, route := range router.Routes() {
		registry.RegisterRoute(route.Method, route.Path)
	}
	for path, status := range map[string]int{"/ok": 200, "/legacy": 400, "/panic": 500, "/committed": 202, "/health": 200, "/rejected": 403, "/error": 500, "/missing": 404} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != status {
			t.Fatalf("%s: status %d", path, w.Code)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/stream", nil).WithContext(ctx))
		close(done)
	}()
	time.Sleep(time.Millisecond)
	cancel()
	<-done
	families, err := registry.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]float64{}
	samples := map[string]uint64{}
	for _, family := range families {
		for _, sample := range family.Metric {
			switch family.GetName() {
			case "astra_http_in_flight", "astra_sse_connections":
				if sample.GetGauge().GetValue() != 0 {
					t.Fatal("gauge leaked")
				}
			case "astra_http_requests_total":
				route := ""
				outcome := ""
				for _, label := range sample.Label {
					if label.GetName() == "route" {
						route = label.GetValue()
					}
					if label.GetName() == "outcome" {
						outcome = label.GetValue()
					}
				}
				counts[route+"/"+outcome] += sample.GetCounter().GetValue()
			case "astra_http_request_duration_seconds":
				for _, label := range sample.Label {
					if label.GetName() == "route" {
						samples[label.GetValue()] += sample.GetHistogram().GetSampleCount()
					}
				}
			case "astra_sse_connection_duration_seconds":
				samples["sse"] += sample.GetHistogram().GetSampleCount()
			}
		}
	}
	if counts["/legacy/platform_failure"] != 1 || counts["/committed/panic"] != 1 || counts["/rejected/rejected"] != 1 || counts["unmatched/rejected"] != 1 {
		t.Fatal(counts)
	}
	if samples["/stream"] != 0 || samples["sse"] != 1 || samples["/ok"] != 1 {
		t.Fatal(samples)
	}
}

func TestActualHTTPMetricLabelsIgnoreDistinctIdentityAndPaths(t *testing.T) {
	registry := metrics.New("submission-service")
	router := gin.New()
	router.Use(NewRequestMetadataMiddleware(), UnifiedLogger(zap.NewNop(), registry), Recovery(zap.NewNop()))
	router.GET("/submissions/:submission_id", func(c *gin.Context) { c.Status(200) })
	registry.RegisterRoute("GET", "/submissions/:submission_id")
	for i := 0; i < 1000; i++ {
		request := httptest.NewRequest("GET", fmt.Sprintf("/submissions/%d?attempt_id=%s", i, uuid.NewString()), nil)
		request.Header.Set("X-Request-ID", uuid.NewString())
		request.Header.Set("X-User-ID", fmt.Sprint(i))
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != 200 {
			t.Fatal(response.Code)
		}
	}
	families, err := registry.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range families {
		if family.GetName() == "astra_http_requests_total" || family.GetName() == "astra_http_request_duration_seconds" {
			if len(family.Metric) != 1 {
				t.Fatal("identity/path grew series", family.GetName(), len(family.Metric))
			}
			for _, label := range family.Metric[0].Label {
				switch label.GetName() {
				case "service", "route", "method", "status_class", "outcome":
				default:
					t.Fatal("identity dimension leaked", label)
				}
				if label.GetName() == "route" && label.GetValue() != "/submissions/:submission_id" {
					t.Fatal(label)
				}
			}
		}
	}
}
