package judge

import (
	"context"
	"encoding/json"
	"go-judge-system/pkg/judge/internal/legacy"
	"go-judge-system/pkg/requestctx"
	"strings"
	"testing"
	"time"
)

const fixtureAttempt = "22345678-1234-4234-8234-123456789abc"
const fixtureCorrelation = "12345678-1234-4234-8234-123456789abc"

// Frozen original structs are compiled verbatim from reviewed develop 8c377b0.
// Business fields below are compared in both directions through real JSON.
func historicalJob(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var value map[string]any
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatal(err)
	}
	delete(value, "correlation_id")
	return value
}

func TestProductionJobResultCompatibilityMatrix(t *testing.T) {
	for _, kind := range []string{"job", "result"} {
		for _, newProducer := range []bool{false, true} {
			for _, newConsumer := range []bool{false, true} {
				t.Run(kind+"/producer_new="+boolName(newProducer)+"/consumer_new="+boolName(newConsumer), func(t *testing.T) {
					var producer any
					if kind == "job" {
						if newProducer {
							producer = JobMessage{SubmissionID: 1, ProblemID: 2, AttemptID: fixtureAttempt, Language: "GO", SourceCode: "SHORT_SOURCE_SENTINEL", EnqueuedAt: time.Unix(1, 0).UTC(), CorrelationID: fixtureCorrelation}
						} else {
							producer = legacy.JobMessage{SubmissionID: 1, ProblemID: 2, AttemptID: fixtureAttempt, Language: "GO", SourceCode: "SHORT_SOURCE_SENTINEL", EnqueuedAt: time.Unix(1, 0).UTC()}
						}
					} else {
						if newProducer {
							producer = ResultMessage{SubmissionID: 1, AttemptID: fixtureAttempt, Status: "ACCEPTED", TestCases: []TestCaseResultItem{{Index: 1, Status: "ACCEPTED"}}, CorrelationID: fixtureCorrelation}
						} else {
							producer = legacy.ResultMessage{SubmissionID: 1, AttemptID: fixtureAttempt, Status: "ACCEPTED", TestCases: []legacy.TestCaseResultItem{{Index: 1, Status: "ACCEPTED"}}}
						}
					}
					data, err := json.Marshal(producer)
					if err != nil {
						t.Fatal(err)
					}
					var consumer any
					if kind == "job" {
						if newConsumer {
							consumer = &JobMessage{}
						} else {
							consumer = &legacy.JobMessage{}
						}
					} else {
						if newConsumer {
							consumer = &ResultMessage{}
						} else {
							consumer = &legacy.ResultMessage{}
						}
					}
					if err := json.Unmarshal(data, consumer); err != nil {
						t.Fatal(err)
					}
					decoded, err := json.Marshal(consumer)
					if err != nil {
						t.Fatal(err)
					}
					before, _ := json.Marshal(historicalJob(t, data))
					after, _ := json.Marshal(historicalJob(t, decoded))
					if string(before) != string(after) {
						t.Fatalf("business wire changed %s != %s", before, after)
					}
					if newConsumer {
						correlation := ""
						switch value := consumer.(type) {
						case *JobMessage:
							correlation = value.CorrelationID
						case *ResultMessage:
							correlation = value.CorrelationID
						}
						if newProducer && correlation != fixtureCorrelation {
							t.Fatal("new correlation lost")
						}
						ctx := AttemptContext(context.Background(), correlation, fixtureAttempt)
						id, source := requestctx.Correlation(ctx)
						expected, origin := fixtureAttempt, "legacy_attempt"
						if newProducer {
							expected, origin = fixtureCorrelation, "propagated"
						}
						if id != expected || source != origin {
							t.Fatal(id, source)
						}
					}
				})
			}
		}
	}
}
func boolName(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func TestProductionOptionalMetadataToleranceAndBusinessErrors(t *testing.T) {
	values := []string{"", `,"correlation_id":null`, `,"correlation_id":""`, `,"correlation_id":17`, `,"correlation_id":{}`, `,"correlation_id":[]`, `,"correlation_id":"bad"`, `,"correlation_id":"` + strings.ToUpper(fixtureCorrelation) + `"`, `,"correlation_id":"` + strings.Repeat("x", 4096) + `"`, `,"correlation_id":"` + fixtureCorrelation + `","correlation_id":"` + fixtureCorrelation + `"`}
	for _, property := range values {
		for _, kind := range []string{"job", "result"} {
			data := []byte(`{"submission_id":1,"problem_id":2,"attempt_id":"` + strings.ToUpper(fixtureAttempt) + `","status":"ACCEPTED","unknown_future_property":{"retained_by_old_reader":true}` + property + `}`)
			id := ""
			if kind == "job" {
				var m JobMessage
				if err := json.Unmarshal(data, &m); err != nil {
					t.Fatal(err)
				}
				id = m.CorrelationID
			} else {
				var m ResultMessage
				if err := json.Unmarshal(data, &m); err != nil {
					t.Fatal(err)
				}
				id = m.CorrelationID
			}
			if id != "" {
				t.Fatal("unusable metadata accepted")
			}
			ctx := PayloadContext(context.Background(), data)
			got, source := requestctx.Correlation(ctx)
			if got != fixtureAttempt || source != "legacy_attempt" {
				t.Fatal(got, source)
			}
		}
	}
	for _, data := range []string{`{"submission_id":"bad"}`, `{"attempt_id":19}`, `{"submission_id":1`, `[]`} {
		var job JobMessage
		var result ResultMessage
		if json.Unmarshal([]byte(data), &job) == nil || json.Unmarshal([]byte(data), &result) == nil {
			t.Fatalf("business error accepted: %s", data)
		}
	}
}
func TestDurableFallbackReconstructionAndInvalidBoth(t *testing.T) {
	ctx := context.Background()
	for i := 0; i < 4; i++ {
		id, _ := requestctx.Correlation(ctx)
		result := ResultMessage{SubmissionID: 1, AttemptID: strings.ToUpper(fixtureAttempt), CorrelationID: id, Status: "ACCEPTED"}
		data, err := json.Marshal(result)
		if err != nil {
			t.Fatal(err)
		}
		ctx = PayloadContext(ctx, data)
		id, source := requestctx.Correlation(ctx)
		if id != fixtureAttempt || source != "legacy_attempt" {
			t.Fatal(id, source)
		}
	}
	ctx = AttemptContext(ctx, "bad", "bad")
	if id, source := requestctx.Correlation(ctx); id != "" || source != "" {
		t.Fatal("fabricated historical identity")
	}
}
