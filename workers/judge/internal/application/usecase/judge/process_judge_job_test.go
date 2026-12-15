package judge

import (
	"context"
	"errors"
	"testing"

	pkgjudge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/requestctx"
	"go-judge-system/workers/judge/internal/application/port/outbound"
	workerdomain "go-judge-system/workers/judge/internal/domain"

	"go.uber.org/zap"
)

type fakeMetadataReader struct {
	metadata outbound.ProblemTestCaseMetadata
	err      error
}

func (f *fakeMetadataReader) GetTestCaseMetadata(context.Context, int64) (outbound.ProblemTestCaseMetadata, error) {
	return f.metadata, f.err
}

type fakeOfficialLoader struct {
	testCases []outbound.ExecutionTestCase
	err       error
}

func (f *fakeOfficialLoader) Load(context.Context, outbound.ProblemTestCaseMetadata) (outbound.OfficialTestCaseBundle, error) {
	return outbound.OfficialTestCaseBundle{
		TestCases:       f.testCases,
		TestCount:       len(f.testCases),
		Version:         1,
		DatasetChecksum: "checksum-test",
	}, f.err
}

type fakeExecutor struct {
	req    outbound.ExecutionRequest
	result *outbound.ExecutionResult
	err    error
}

func (f *fakeExecutor) Execute(_ context.Context, req outbound.ExecutionRequest) (*outbound.ExecutionResult, error) {
	f.req = req
	return f.result, f.err
}

type fakeResultPublisher struct {
	submissionID int64
	attemptID    string
	result       *outbound.ExecutionResult
}

func (f *fakeResultPublisher) PublishResult(
	_ context.Context,
	submissionID int64,
	attemptID string,
	result *outbound.ExecutionResult,
) error {
	f.submissionID = submissionID
	f.attemptID = attemptID
	f.result = result
	return nil
}

func TestProcessJudgeJobUsesOfficialLoaderSharedExecutorAndSanitizesResult(t *testing.T) {
	t.Parallel()

	expected := "2\n"
	input := "1\n"
	publisher := &fakeResultPublisher{}
	executor := &fakeExecutor{
		result: &outbound.ExecutionResult{
			Status: "WRONG_ANSWER",
			TestCases: []outbound.TestCaseResult{
				{Index: 1, Status: "WRONG_ANSWER", Input: &input, ExpectedOutput: &expected},
			},
		},
	}
	useCase := NewProcessJudgeJobUseCase(
		executor,
		publisher,
		&fakeMetadataReader{metadata: outbound.ProblemTestCaseMetadata{
			ProblemID: 42, TestCount: 1, Version: 1, TimeLimitMS: 1_000, MemoryLimitKB: 524_288,
		}},
		&fakeOfficialLoader{testCases: []outbound.ExecutionTestCase{{Index: 1, Stdin: input, ExpectedOutput: &expected}}},
		zap.NewNop(),
	)

	err := useCase.Execute(context.Background(), &pkgjudge.JobMessage{
		SubmissionID: 99,
		ProblemID:    42,
		AttemptID:    "attempt-a",
		Language:     "GO",
		SourceCode:   "package main\nfunc main(){}",
	})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if publisher.submissionID != 99 || publisher.attemptID != "attempt-a" {
		t.Fatalf("published submission/attempt = %d/%q", publisher.submissionID, publisher.attemptID)
	}
	if !executor.req.StopOnFirstFailure {
		t.Fatal("StopOnFirstFailure = false, want true for submission")
	}
	wantLimits := outbound.ExecutionLimits{TimeLimitMS: 1_000, MemoryLimitKB: 524_288}
	if executor.req.Limits != wantLimits {
		t.Errorf("execution limits = %+v, want %+v", executor.req.Limits, wantLimits)
	}
	if executor.req.TestcaseDataset == nil || executor.req.TestcaseDataset.ProblemID != 42 || executor.req.TestcaseDataset.Version != 1 || executor.req.TestcaseDataset.DatasetChecksum != "checksum-test" {
		t.Fatalf("testcase dataset identity = %#v, want authoritative loader provenance", executor.req.TestcaseDataset)
	}
	if publisher.result.TestCases[0].Input != nil || publisher.result.TestCases[0].ExpectedOutput != nil {
		t.Fatalf("hidden testcase data leaked in result: %#v", publisher.result.TestCases[0])
	}
}

func TestProcessJudgeJobDoesNotExecuteWithoutOfficialLimits(t *testing.T) {
	t.Parallel()

	executor := &fakeExecutor{result: &outbound.ExecutionResult{Status: "ACCEPTED"}}
	publisher := &fakeResultPublisher{}
	useCase := NewProcessJudgeJobUseCase(
		executor,
		publisher,
		&fakeMetadataReader{metadata: outbound.ProblemTestCaseMetadata{ProblemID: 42, TestCount: 1, Version: 1}},
		&fakeOfficialLoader{testCases: []outbound.ExecutionTestCase{{Index: 1}}},
		zap.NewNop(),
	)

	err := useCase.Execute(context.Background(), &pkgjudge.JobMessage{
		SubmissionID: 99, ProblemID: 42, AttemptID: "attempt-a", Language: "CPP",
	})
	if err == nil || workerdomain.IsNonRetryable(err) {
		t.Errorf("Execute() error = %v, want retryable missing-limit error", err)
	}
	if len(executor.req.TestCases) != 0 {
		t.Error("executor was called without official limits")
	}
	if publisher.result != nil {
		t.Errorf("published %s without official limits", publisher.result.Status)
	}
}

func TestProcessJudgeJobReturnsRetryableErrorWithoutPublishing(t *testing.T) {
	t.Parallel()

	wantErr := errors.New("problem-service unavailable")
	publisher := &fakeResultPublisher{}
	useCase := NewProcessJudgeJobUseCase(
		&fakeExecutor{},
		publisher,
		&fakeMetadataReader{err: wantErr},
		&fakeOfficialLoader{},
		zap.NewNop(),
	)

	err := useCase.Execute(context.Background(), &pkgjudge.JobMessage{SubmissionID: 99, ProblemID: 42, AttemptID: "attempt-a"})
	if !errors.Is(err, wantErr) {
		t.Fatalf("Execute() error = %v, want %v", err, wantErr)
	}
	if publisher.result != nil {
		t.Fatalf("published result = %#v, want nil", publisher.result)
	}
}

func TestProcessJudgeJobPublishesUserCodeVerdictsWithoutSystemError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name             string
		result           *outbound.ExecutionResult
		want             string
		wantErrorMessage *string
	}{
		{
			name:   "compilation error",
			result: &outbound.ExecutionResult{Status: "COMPILATION_ERROR", CompileOutput: stringPtr("main.go:3:2: undefined: x")},
			want:   "COMPILATION_ERROR",
		},
		{
			name: "runtime error",
			result: &outbound.ExecutionResult{
				Status:       "RUNTIME_ERROR",
				ErrorMessage: stringPtr("panic: runtime error: index out of range"),
				TestCases:    []outbound.TestCaseResult{{Index: 1, Status: "RUNTIME_ERROR"}},
			},
			want:             "RUNTIME_ERROR",
			wantErrorMessage: stringPtr("panic: runtime error: index out of range"),
		},
		{
			name: "time limit",
			result: &outbound.ExecutionResult{
				Status:    "TIME_LIMIT_EXCEEDED",
				TestCases: []outbound.TestCaseResult{{Index: 1, Status: "TIME_LIMIT_EXCEEDED"}},
			},
			want: "TIME_LIMIT_EXCEEDED",
		},
		{
			name: "memory limit",
			result: &outbound.ExecutionResult{
				Status:    "MEMORY_LIMIT_EXCEEDED",
				TestCases: []outbound.TestCaseResult{{Index: 1, Status: "MEMORY_LIMIT_EXCEEDED"}},
			},
			want: "MEMORY_LIMIT_EXCEEDED",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			publisher := &fakeResultPublisher{}
			useCase := NewProcessJudgeJobUseCase(
				&fakeExecutor{result: tt.result},
				publisher,
				&fakeMetadataReader{metadata: outbound.ProblemTestCaseMetadata{
					ProblemID: 42, TestCount: 1, Version: 1, TimeLimitMS: 2_000, MemoryLimitKB: 262_144,
				}},
				&fakeOfficialLoader{testCases: []outbound.ExecutionTestCase{{Index: 1, Stdin: "1\n"}}},
				zap.NewNop(),
			)

			err := useCase.Execute(context.Background(), &pkgjudge.JobMessage{
				SubmissionID: 99,
				ProblemID:    42,
				AttemptID:    "attempt-a",
				Language:     "GO",
				SourceCode:   "package main\nfunc main(){}",
			})
			if err != nil {
				t.Fatalf("Execute() error = %v", err)
			}
			if publisher.result == nil || publisher.result.Status != tt.want {
				t.Fatalf("published result = %#v, want %s", publisher.result, tt.want)
			}
			if !sameStringPtr(publisher.result.ErrorMessage, tt.wantErrorMessage) {
				t.Fatalf("published error message = %v, want %v", publisher.result.ErrorMessage, tt.wantErrorMessage)
			}
		})
	}
}

func TestProcessJudgeJobPublishesNonRetryableSystemError(t *testing.T) {
	t.Parallel()

	publisher := &fakeResultPublisher{}
	useCase := NewProcessJudgeJobUseCase(
		&fakeExecutor{},
		publisher,
		&fakeMetadataReader{err: workerdomain.MarkNonRetryable(errors.New("testcase not found"))},
		&fakeOfficialLoader{},
		zap.NewNop(),
	)

	err := useCase.Execute(context.Background(), &pkgjudge.JobMessage{SubmissionID: 99, ProblemID: 42, AttemptID: "attempt-a"})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if publisher.result == nil || publisher.result.Status != "SYSTEM_ERROR" {
		t.Fatalf("published result = %#v, want SYSTEM_ERROR", publisher.result)
	}
	if publisher.result.ErrorMessage == nil || *publisher.result.ErrorMessage != "The judge could not complete this submission." {
		t.Fatalf("published public error message = %v", publisher.result.ErrorMessage)
	}
}

func stringPtr(value string) *string {
	return &value
}

func sameStringPtr(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

type diagnosticResultPublisher struct {
	id, source string
	result     *outbound.ExecutionResult
}

func (p *diagnosticResultPublisher) PublishResult(ctx context.Context, _ int64, _ string, result *outbound.ExecutionResult) error {
	p.id, p.source = requestctx.Correlation(ctx)
	p.result = result
	return nil
}
func TestFailureResultRetainsHistoricalCorrelation(t *testing.T) {
	const attempt = "22345678-1234-4234-8234-123456789abc"
	publisher := &diagnosticResultPublisher{}
	uc := NewProcessJudgeJobUseCase(&fakeExecutor{}, publisher, &fakeMetadataReader{err: workerdomain.MarkNonRetryable(errors.New("SHORT_DEPENDENCY_SENTINEL"))}, &fakeOfficialLoader{}, zap.NewNop())
	if err := uc.Execute(context.Background(), &pkgjudge.JobMessage{SubmissionID: 1, AttemptID: attempt}); err != nil {
		t.Fatal(err)
	}
	if publisher.id != attempt || publisher.source != "legacy_attempt" || publisher.result.Status != "SYSTEM_ERROR" {
		t.Fatal("failure result lost durable diagnostics")
	}
}

func TestQueueDriverStaysInsideExecutor(t *testing.T) {
	secret := "private driver text"
	for _, mode := range []string{pkgjudge.QueueCPP, "unknown"} {
		publisher := &fakeResultPublisher{}
		executor := &fakeExecutor{result: &outbound.ExecutionResult{Status: "COMPILATION_ERROR", CompileOutput: &secret, ErrorMessage: &secret, Diagnostics: []outbound.CodeDiagnostic{{Message: secret}}, TestCases: []outbound.TestCaseResult{{Stderr: &secret, ActualOutput: &secret}}}}
		uc := NewProcessJudgeJobUseCase(executor, publisher, &fakeMetadataReader{metadata: outbound.ProblemTestCaseMetadata{JudgeMode: mode, ProblemID: 42, TestCount: 1, Version: 1, TimeLimitMS: 1000, MemoryLimitKB: 65536}}, &fakeOfficialLoader{testCases: []outbound.ExecutionTestCase{{Index: 1}}}, zap.NewNop())
		msg := &pkgjudge.JobMessage{SubmissionID: 99, ProblemID: 42, AttemptID: "attempt", Language: "CPP", SourceCode: "void queue_push(int) {}"}
		if err := uc.Execute(context.Background(), msg); err != nil {
			t.Fatal(err)
		}
		if publisher.attemptID != msg.AttemptID || publisher.submissionID != 99 {
			t.Fatal("lost correlation")
		}
		r := publisher.result
		if mode == "unknown" {
			if executor.req.SourceCode != "" || r.Status != "SYSTEM_ERROR" {
				t.Fatal("unknown mode executed")
			}
			continue
		}
		if len(executor.req.SourceCode) <= len(msg.SourceCode) || executor.req.Limits.MemoryLimitKB != 65536 || r.CompileOutput == nil || *r.CompileOutput == secret || r.ErrorMessage != nil || len(r.Diagnostics) != 0 || r.TestCases[0].Stderr != nil || r.TestCases[0].ActualOutput != nil {
			t.Fatal("driver or privacy mismatch")
		}
	}
}
