package execute

import (
	"context"
	"errors"
	judgepb "github.com/criyle/go-judge/pb"
	"go-judge-system/pkg/metrics"
	"go-judge-system/workers/judge/internal/application/port/outbound"
	"go.uber.org/zap"
	"testing"
)

func TestMeasuredExecutorCountsOverallResultsAndBalancesFailures(t *testing.T) {
	for _, verdict := range []string{"ACCEPTED", "WRONG_ANSWER", "COMPILATION_ERROR", "RUNTIME_ERROR", "TIME_LIMIT_EXCEEDED", "MEMORY_LIMIT_EXCEEDED", "OUTPUT_LIMIT_EXCEEDED", "SYSTEM_ERROR", "panic"} {
		t.Run(verdict, func(t *testing.T) {
			registry := metrics.New("judge-worker")
			rpc := &fakeExecutorRPC{handler: func(_ context.Context, req *judgepb.Request) (*judgepb.Response, error) {
				if verdict == "panic" {
					panic("SHORT_EXECUTOR_SENTINEL")
				}
				if verdict == "SYSTEM_ERROR" {
					return nil, errors.New("SHORT_EXECUTOR_SENTINEL")
				}
				if isCompileRequest(req) {
					if verdict == "COMPILATION_ERROR" {
						return &judgepb.Response{Results: []*judgepb.Response_Result{{Status: judgepb.Response_Result_NonZeroExitStatus}}}, nil
					}
					return compileAccepted("fixture-executable"), nil
				}
				status := judgepb.Response_Result_Accepted
				switch verdict {
				case "RUNTIME_ERROR":
					status = judgepb.Response_Result_NonZeroExitStatus
				case "TIME_LIMIT_EXCEEDED":
					status = judgepb.Response_Result_TimeLimitExceeded
				case "MEMORY_LIMIT_EXCEEDED":
					status = judgepb.Response_Result_MemoryLimitExceeded
				case "OUTPUT_LIMIT_EXCEEDED":
					status = judgepb.Response_Result_OutputLimitExceeded
				}
				if status != judgepb.Response_Result_Accepted {
					return &judgepb.Response{Results: []*judgepb.Response_Result{{Status: status}}}, nil
				}
				if verdict == "WRONG_ANSWER" {
					return acceptedResults("different output"), nil
				}
				return acceptedResults("ok\n"), nil
			}}
			executor := NewMeasuredCodeExecutor(NewGoJudgeClient(rpc, zap.NewNop()), registry)
			func() {
				defer func() {
					if r := recover(); r != nil && verdict != "panic" {
						panic(r)
					}
				}()
				result, err := executor.Execute(context.Background(), outbound.ExecutionRequest{Language: "CPP", SourceCode: "int main(){}", TestCases: []outbound.ExecutionTestCase{{Index: 1, ID: "1", Kind: "official", ExpectedOutput: stringPtr("ok\n")}}})
				if verdict != "SYSTEM_ERROR" && verdict != "panic" && (err != nil || result.Status != verdict) {
					t.Fatalf("%v %v", result, err)
				}
				if verdict == "SYSTEM_ERROR" && err == nil {
					t.Fatal("execution failure lost")
				}
			}()
			families, err := registry.Registry.Gather()
			if err != nil {
				t.Fatal(err)
			}
			var executions, failures float64
			var durationCount uint64
			expected := verdict
			if verdict == "panic" {
				expected = "SYSTEM_ERROR"
			}
			for _, family := range families {
				for _, sample := range family.Metric {
					switch family.GetName() {
					case "astra_judge_executions_total":
						executions += sample.GetCounter().GetValue()
						for _, label := range sample.Label {
							if label.GetName() == "verdict" && label.GetValue() != expected {
								t.Fatal(label)
							}
						}
					case "astra_judge_execution_duration_seconds":
						durationCount += sample.GetHistogram().GetSampleCount()
					case "astra_judge_in_flight":
						if sample.GetGauge().GetValue() != 0 {
							t.Fatal("execution gauge leaked")
						}
					case "astra_platform_failures_total":
						failures += sample.GetCounter().GetValue()
					}
				}
			}
			if executions != 1 || durationCount != 1 {
				t.Fatalf("duplicate/missing overall execution %v %v", executions, durationCount)
			}
			expectedFailures := float64(0)
			if expected == "SYSTEM_ERROR" {
				expectedFailures = 1
			}
			if failures != expectedFailures {
				t.Fatalf("user verdict became platform failure: %v", failures)
			}
		})
	}
}
