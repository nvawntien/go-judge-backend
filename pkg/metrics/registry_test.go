package metrics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"net/http/httptest"
	"os"
	"reflect"
	"sort"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestRegistryFamiliesLabelsCountsAndIsolation(t *testing.T) {
	r := New("submission-service")
	other := New("submission-service")
	r.RegisterRoute("POST", "/api/v1/submissions")
	request := r.BeginHTTP()
	request.Finish("/api/v1/submissions", "POST", 400, "platform_failure", "", time.Second)
	rpc := r.BeginRPC("/pb.Executor/Exec", "client", "executor")
	rpc("Internal", "platform_failure")
	rpc("Internal", "platform_failure")
	judge := r.BeginJudge()
	judge("WRONG_ANSWER")
	judge("WRONG_ANSWER")
	r.PersistedVerdict("ACCEPTED")
	r.Observe("outbox", Sample{Pending: 3, Exhausted: 1, OldestAge: 12}, nil, time.Unix(100, 0))
	r.Observe("kafka_lag", Sample{Lag: 2, Group: "submission-service-v1", Topic: "judge.submission.results"}, nil, time.Unix(100, 0))
	families, err := r.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	required := map[string]bool{"astra_http_requests_total": false, "astra_http_request_duration_seconds": false, "astra_http_in_flight": false, "astra_grpc_requests_total": false, "astra_grpc_request_duration_seconds": false, "astra_grpc_in_flight": false, "astra_judge_executions_total": false, "astra_judge_execution_duration_seconds": false, "astra_submission_verdicts_persisted_total": false, "astra_platform_failures_total": false, "astra_outbox_pending": false, "astra_kafka_consumer_lag": false, "astra_observation_success": false, "astra_observation_last_success_timestamp_seconds": false, "go_goroutines": false, "process_cpu_seconds_total": false, "process_resident_memory_bytes": false}
	for _, family := range families {
		if _, ok := required[family.GetName()]; ok {
			required[family.GetName()] = true
		}
		for _, sample := range family.Metric {
			for _, label := range sample.Label {
				if label.GetName() == "service" && label.GetValue() != "submission-service" {
					t.Fatal("wrong process identity")
				}
			}
		}
	}
	for name, seen := range required {
		if !seen {
			t.Error("missing actual family", name)
		}
	}
	if got := testutil.ToFloat64(r.httpRequests.WithLabelValues("/api/v1/submissions", "POST", "4xx", "platform_failure")); got != 1 {
		t.Fatal(got)
	}
	if testutil.ToFloat64(r.httpFlight) != 0 || testutil.ToFloat64(r.rpcFlight.WithLabelValues("client")) != 0 || testutil.ToFloat64(r.judgeFlight) != 0 {
		t.Fatal("in-flight leak")
	}
	if testutil.ToFloat64(r.judgeExecutions.WithLabelValues("WRONG_ANSWER")) != 1 || testutil.ToFloat64(r.verdicts.WithLabelValues("ACCEPTED")) != 1 {
		t.Fatal("wrong event boundary counts")
	}
	if testutil.ToFloat64(other.httpFlight) != 0 {
		t.Fatal("registry collision")
	}
	for _, family := range families {
		if family.GetName() == "astra_http_request_duration_seconds" {
			h := family.Metric[0].GetHistogram()
			if h.GetSampleCount() != 1 || len(h.Bucket) != 11 {
				t.Fatal("wrong frozen histogram", h)
			}
			for _, label := range family.Metric[0].Label {
				if label.GetName() == "outcome" || label.GetName() == "status_class" {
					t.Fatal("expanded histogram labels")
				}
			}
		}
	}
}
func TestGatheredServiceIdentity(t *testing.T) {
	for _, tc := range []struct{ name, input, want string }{
		{"notification", "notification-service", "notification-service"},
		{"learning", "learning-service", "learning-service"},
		{"contest", "contest-service", "contest-service"},
		{"ai", "ai-service", "ai-service"},
		{"arbitrary", "unlisted-service", "unknown"},
		{"empty", "", "unknown"},
		{"case", "Contest-Service", "unknown"},
		{"whitespace", " contest-service ", "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := New(tc.input)
			families, err := r.Registry.Gather()
			if err != nil {
				t.Fatal(err)
			}
			if len(families) == 0 {
				t.Fatal("no gathered metric families")
			}
			for _, family := range families {
				for _, sample := range family.GetMetric() {
					var service string
					for _, label := range sample.GetLabel() {
						if label.GetName() == "service" {
							service = label.GetValue()
						}
					}
					if service != tc.want {
						t.Errorf("%s gathered service = %q, want %q", family.GetName(), service, tc.want)
					}
				}
			}
		})
	}
}
func TestDistinctDiagnosticInputsCannotGrowMetricLabels(t *testing.T) {
	r := New("submission-service")
	r.RegisterRoute("GET", "/api/v1/submissions/:submission_id")
	for i := 0; i < 1000; i++ {
		q := r.BeginHTTP()
		q.Finish("/api/v1/submissions/"+fmt.Sprint(i), "UNTRUSTED"+fmt.Sprint(i), 404, "untrusted-outcome", "", time.Millisecond)
		r.BeginRPC("/user/"+fmt.Sprint(i), "untrusted", "host-"+fmt.Sprint(i))("untrusted-status", "rejected")
	}
	families, err := r.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range families {
		if !strings.HasPrefix(family.GetName(), "astra_") {
			continue
		}
		if len(family.Metric) > 1 {
			t.Fatalf("unbounded family %s %d", family.GetName(), len(family.Metric))
		}
		for _, sample := range family.Metric {
			for _, label := range sample.Label {
				if strings.Contains(label.GetValue(), "user/") || strings.Contains(label.GetValue(), "host-") || strings.Contains(label.GetValue(), "untrusted") || strings.Contains(label.GetValue(), "UNTRUSTED") {
					t.Fatal("input became label", label)
				}
			}
		}
	}
	response := httptest.NewRecorder()
	r.Handler().ServeHTTP(response, httptest.NewRequest("GET", "/metrics", nil))
	if response.Code != 200 || !strings.Contains(response.Body.String(), "process_resident_memory_bytes") {
		t.Fatal("actual scrape failed")
	}
}
func TestUnknownObservationDropsDataAndPreservesFreshness(t *testing.T) {
	r := New("submission-service")
	now := time.Unix(100, 0)
	r.Observe("outbox", Sample{Pending: 0, Exhausted: 0, OldestAge: 0}, nil, now)
	if testutil.ToFloat64(r.outboxPending.WithLabelValues()) != 0 || testutil.ToFloat64(r.observationSuccess.WithLabelValues("outbox")) != 1 {
		t.Fatal("successful zero missing")
	}
	r.Observe("outbox", Sample{}, errors.New("SHORT_OBSERVER_SENTINEL"), now.Add(time.Minute))
	families, err := r.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, family := range families {
		if family.GetName() == "astra_outbox_pending" || family.GetName() == "astra_outbox_oldest_pending_age_seconds" || family.GetName() == "astra_outbox_exhausted" {
			t.Fatal("failure exposed stale data")
		}
	}
	if testutil.ToFloat64(r.observationSuccess.WithLabelValues("outbox")) != 0 || testutil.ToFloat64(r.observationLast.WithLabelValues("outbox")) != 100 {
		t.Fatal("failure refreshed source")
	}
}
func TestObserverTimeoutNoOverlapAndNoLateSuccess(t *testing.T) {
	r := New("submission-service")
	entered, release, returned := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	observer := NewObserver(r, Source{Name: "outbox", Read: func(context.Context) (Sample, error) {
		if calls.Add(1) == 1 {
			close(entered)
		}
		<-release
		defer close(returned)
		return Sample{Pending: 7}, nil
	}})
	done := make(chan struct{})
	go func() { observer.Cycle(context.Background(), 10*time.Millisecond); close(done) }()
	<-entered
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timeout unbounded")
	}
	observer.Cycle(context.Background(), 10*time.Millisecond)
	if calls.Load() != 1 {
		t.Fatal("overlapping observation")
	}
	close(release)
	<-returned
	if testutil.ToFloat64(r.observationSuccess.WithLabelValues("outbox")) != 0 {
		t.Fatal("late success replaced timeout")
	}
	if _, err := r.Registry.Gather(); err != nil {
		t.Fatal(err)
	}
}
func TestObserverPanicIsUnknownAndDoesNotBreakProcessing(t *testing.T) {
	r := New("judge-worker")
	observer := NewObserver(r, Source{Name: "kafka_lag", Read: func(context.Context) (Sample, error) { panic("SHORT_OBSERVER_SENTINEL") }})
	observer.Cycle(context.Background(), time.Second)
	if testutil.ToFloat64(r.observationSuccess.WithLabelValues("kafka_lag")) != 0 {
		t.Fatal("panic counted success")
	}
	finish := r.BeginJudge()
	finish("ACCEPTED")
	if testutil.ToFloat64(r.judgeExecutions.WithLabelValues("ACCEPTED")) != 1 {
		t.Fatal("telemetry failure blocked processing")
	}
}
func TestStreamAndPanicAccountingBalance(t *testing.T) {
	r := New("submission-service")
	request := r.BeginHTTP()
	request.EstablishStream()
	request.EstablishStream()
	if testutil.ToFloat64(r.httpFlight) != 0 || testutil.ToFloat64(r.sseFlight) != 1 {
		t.Fatal("stream in ordinary gauge")
	}
	request.Finish("unmatched", "GET", 200, "panic", "panic", time.Minute)
	request.Balance()
	if testutil.ToFloat64(r.sseFlight) != 0 {
		t.Fatal("stream gauge leaked")
	}
	families, _ := r.Registry.Gather()
	for _, family := range families {
		if family.GetName() == "astra_http_request_duration_seconds" {
			t.Fatal("stream in ordinary latency histogram")
		}
		if family.GetName() == "astra_sse_connection_duration_seconds" && family.Metric[0].GetHistogram().GetSampleCount() != 1 {
			t.Fatal("stream completion duplicated")
		}
	}
}

func TestFrozenMetricContractMatchesActualExposition(t *testing.T) {
	data, err := os.ReadFile("../../tools/observability/contract.json")
	if err != nil {
		t.Fatal(err)
	}
	var frozen struct {
		Metrics struct {
			Families  map[string][]string `json:"families"`
			Transport []float64           `json:"http_duration_buckets_seconds"`
			Judge     []float64           `json:"judge_duration_buckets_seconds"`
		} `json:"metrics"`
	}
	if err := json.Unmarshal(data, &frozen); err != nil {
		t.Fatal(err)
	}
	r := New("submission-service")
	r.BeginHTTP().Finish("unmatched", "GET", 200, "success", "", time.Second)
	stream := r.BeginHTTP()
	stream.EstablishStream()
	stream.Finish("unmatched", "GET", 200, "success", "terminal", time.Second)
	r.BeginRPC("/pb.Executor/Exec", "client", "executor")("Internal", "platform_failure")
	r.BeginJudge()("ACCEPTED")
	r.PersistedVerdict("ACCEPTED")
	r.Observe("outbox", Sample{Pending: 1, Exhausted: 1, OldestAge: 1}, nil, time.Now())
	r.Observe("kafka_lag", Sample{Lag: 1, Group: "submission-service-v1", Topic: "judge.submission.results"}, nil, time.Now())
	families, err := r.Registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, family := range families {
		if !strings.HasPrefix(family.GetName(), "astra_") {
			continue
		}
		expected, ok := frozen.Metrics.Families[family.GetName()]
		if !ok {
			t.Fatal("extra family", family.GetName())
		}
		sort.Strings(expected)
		seen[family.GetName()] = true
		for _, sample := range family.Metric {
			labels := []string{}
			for _, label := range sample.Label {
				labels = append(labels, label.GetName())
			}
			sort.Strings(labels)
			if !reflect.DeepEqual(labels, expected) {
				t.Fatalf("%s labels %v != %v", family.GetName(), labels, expected)
			}
			if h := sample.Histogram; h != nil {
				expectedBuckets := frozen.Metrics.Transport
				if family.GetName() == "astra_judge_execution_duration_seconds" {
					expectedBuckets = frozen.Metrics.Judge
				}
				got := []float64{}
				for _, b := range h.Bucket {
					got = append(got, b.GetUpperBound())
				}
				if !reflect.DeepEqual(got, expectedBuckets) {
					t.Fatalf("%s buckets %v", family.GetName(), got)
				}
			}
		}
	}
	if len(seen) != len(frozen.Metrics.Families) {
		t.Fatalf("missing families: seen=%v frozen=%v", seen, frozen.Metrics.Families)
	}
}
