package user

import (
	"context"
	"errors"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/config"
	"go-judge-system/pkg/metrics"
	"go-judge-system/pkg/middleware"
	"go-judge-system/services/submission/internal/domain/entity"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSubmissionEventsLifecycleUsesActualHandler(t *testing.T) {
	for _, terminal := range []bool{false, true} {
		t.Run(map[bool]string{false: "cancelled", true: "terminal"}[terminal], func(t *testing.T) {
			gin.SetMode(gin.TestMode)
			core, entries := observer.New(zap.DebugLevel)
			log := zap.New(core)
			status := entity.StatusJudging
			if terminal {
				status = entity.StatusAccepted
			}
			repo := &fakeEventsSnapshotRepository{snapshot: &entity.SubmissionStreamSnapshot{SubmissionID: 77, UserID: "owner", AttemptID: "attempt-1", Status: status}}
			tickets := &fakeEventsTicketService{claims: entity.SubmissionStreamTicketClaims{Purpose: entity.SubmissionStreamTicketPurpose, UserID: "owner", SubmissionID: 77}}
			// Cancellation occurs on the first flush after snapshot retrieval.
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			handler := NewSubmissionEventsHandler(repo, tickets, newFakeEventsHub(), config.SSEConfig{HeartbeatInterval: time.Hour}, log)
			router := gin.New()
			registry := metrics.New("submission-service")
			router.Use(middleware.UnifiedLogger(log, registry), middleware.Recovery(log))
			router.GET("/events/:submission_id", handler.Handle)
			registry.RegisterRoute("GET", "/events/:submission_id")
			recorder := httptest.NewRecorder()
			writer := &cancelOnFlush{ResponseRecorder: recorder, cancel: cancel}
			router.ServeHTTP(writer, httptest.NewRequest("GET", "/events/77?ticket=SENSITIVE_SENTINEL", nil).WithContext(ctx))
			if !recorder.Flushed {
				t.Fatal("stream did not flush")
			}
			records := entries.All()
			if len(records) != 2 {
				t.Fatalf("records %v", records)
			}
			if records[0].ContextMap()["event"] != "sse.connection.opened" {
				t.Fatal(records[0])
			}
			fields := records[1].ContextMap()
			want := "cancelled"
			if terminal {
				want = "terminal"
			}
			assertActualStreamMetrics(t, registry, want, 1)
			if fields["event"] != "sse.connection.closed" || fields["outcome"] != want {
				t.Fatal(fields)
			}
		})
	}
}

type cancelOnFlush struct {
	*httptest.ResponseRecorder
	cancel context.CancelFunc
}

func (w *cancelOnFlush) Flush() { w.ResponseRecorder.Flush(); w.cancel() }

func TestSubmissionEventsMetricsShutdownAndWriteFailures(t *testing.T) {
	for _, kind := range []string{"shutdown", "write_after_open", "write_before_open"} {
		t.Run(kind, func(t *testing.T) {
			registry := metrics.New("submission-service")
			repo := &fakeEventsSnapshotRepository{snapshot: &entity.SubmissionStreamSnapshot{SubmissionID: 77, UserID: "owner", AttemptID: "attempt-1", Status: entity.StatusJudging}}
			tickets := &fakeEventsTicketService{claims: entity.SubmissionStreamTicketClaims{Purpose: entity.SubmissionStreamTicketPurpose, UserID: "owner", SubmissionID: 77}}
			hub := newFakeEventsHub()
			if kind == "shutdown" {
				close(hub.events)
			}
			handler := NewSubmissionEventsHandler(repo, tickets, hub, config.SSEConfig{HeartbeatInterval: time.Hour}, zap.NewNop())
			router := gin.New()
			router.Use(middleware.UnifiedLogger(zap.NewNop(), registry), middleware.Recovery(zap.NewNop()))
			router.GET("/events/:submission_id", handler.Handle)
			registry.RegisterRoute("GET", "/events/:submission_id")
			recorder := httptest.NewRecorder()
			writer := &failStreamWrite{ResponseRecorder: recorder, remaining: 99}
			if kind == "write_after_open" {
				writer.remaining = 1
			}
			if kind == "write_before_open" {
				writer.remaining = 0
			}
			router.ServeHTTP(writer, httptest.NewRequest("GET", "/events/77?ticket=SHORT_TICKET_SENTINEL", nil))
			outcome := kind
			if kind != "shutdown" {
				outcome = "write_failed"
			}
			count := uint64(1)
			if kind == "write_before_open" {
				count = 0
			}
			assertActualStreamMetrics(t, registry, outcome, count)
		})
	}
}

type failStreamWrite struct {
	*httptest.ResponseRecorder
	remaining int
}

func (w *failStreamWrite) Write(p []byte) (int, error) {
	if w.remaining == 0 {
		return 0, errors.New("SHORT_WRITE_SENTINEL")
	}
	w.remaining--
	return w.ResponseRecorder.Write(p)
}
func assertActualStreamMetrics(t *testing.T, registry *metrics.Registry, outcome string, want uint64) {
	t.Helper()
	families, err := registry.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	var streams, ordinary uint64
	for _, family := range families {
		for _, sample := range family.Metric {
			switch family.GetName() {
			case "astra_http_in_flight", "astra_sse_connections":
				if sample.GetGauge().GetValue() != 0 {
					t.Fatal("stream accounting leak")
				}
			case "astra_sse_connection_duration_seconds":
				streams += sample.GetHistogram().GetSampleCount()
				for _, label := range sample.Label {
					if label.GetName() == "outcome" && label.GetValue() != outcome {
						t.Fatal(label)
					}
				}
			case "astra_http_request_duration_seconds":
				ordinary += sample.GetHistogram().GetSampleCount()
			}
		}
	}
	if streams != want || ordinary != 1-want {
		t.Fatalf("stream=%v ordinary=%v", streams, ordinary)
	}
}
