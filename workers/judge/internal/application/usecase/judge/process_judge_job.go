package judge

import (
	"context"
	"fmt"
	logctx "go-judge-system/pkg/logger"
	"time"

	"go-judge-system/pkg/judge"
	"go-judge-system/pkg/metrics"
	"go-judge-system/workers/judge/internal/application/port/outbound"
	workerdomain "go-judge-system/workers/judge/internal/domain"
	"go.uber.org/zap"
)

type ProcessJudgeJobUseCase struct {
	metrics         *metrics.Registry
	executor        outbound.CodeExecutor
	resultPublisher outbound.ResultPublisher
	metadataReader  outbound.ProblemTestCaseMetadataReader
	testCaseLoader  outbound.OfficialTestCaseLoader
	logger          *zap.Logger
}

func NewProcessJudgeJobUseCase(executor outbound.CodeExecutor, resultPublisher outbound.ResultPublisher,
	metadataReader outbound.ProblemTestCaseMetadataReader, testCaseLoader outbound.OfficialTestCaseLoader,
	logger *zap.Logger,
) *ProcessJudgeJobUseCase {
	return NewProcessJudgeJobUseCaseWithMetrics(executor, resultPublisher, metadataReader, testCaseLoader, logger, nil)
}

func NewProcessJudgeJobUseCaseWithMetrics(executor outbound.CodeExecutor, resultPublisher outbound.ResultPublisher,
	metadataReader outbound.ProblemTestCaseMetadataReader, testCaseLoader outbound.OfficialTestCaseLoader,
	logger *zap.Logger, registry *metrics.Registry,
) *ProcessJudgeJobUseCase {
	return &ProcessJudgeJobUseCase{
		metrics:         registry,
		executor:        executor,
		resultPublisher: resultPublisher,
		metadataReader:  metadataReader,
		testCaseLoader:  testCaseLoader,
		logger:          logger,
	}
}

func (u *ProcessJudgeJobUseCase) Execute(ctx context.Context, jobMsg *judge.JobMessage) error {
	ctx = judge.AttemptContext(ctx, jobMsg.CorrelationID, jobMsg.AttemptID)
	logctx.FromAttempt(ctx, u.logger, jobMsg.AttemptID).Info(
		"processing judge job",
		zap.Int64("submission_id", jobMsg.SubmissionID),
		zap.Int64("problem_id", jobMsg.ProblemID),
		zap.String("attempt_id", jobMsg.AttemptID),
		zap.String("language", jobMsg.Language),
	)

	metadata, err := u.metadataReader.GetTestCaseMetadata(ctx, jobMsg.ProblemID)
	if err != nil {
		return u.handleProcessingError(ctx, jobMsg, "fetch testcase metadata", err)
	}
	if err := workerdomain.ValidateOfficialExecutionLimits(metadata.TimeLimitMS, metadata.MemoryLimitKB); err != nil {
		return u.handleProcessingError(ctx, jobMsg, "validate official execution limits", err)
	}

	source, err := workerdomain.ComposeOfficial(metadata.JudgeMode, metadata.ForbidIncludes, jobMsg.Language, jobMsg.SourceCode)
	if err != nil {
		return u.handleProcessingError(ctx, jobMsg, "validate component", err)
	}
	bundle, err := u.testCaseLoader.Load(ctx, metadata)
	if err != nil {
		return u.handleProcessingError(ctx, jobMsg, "load official testcases", err)
	}

	started := time.Now()
	logctx.FromAttempt(ctx, u.logger, jobMsg.AttemptID).Info("Judge execution started", zap.String("event", "judge.execution.started"), zap.Int64("submission_id", jobMsg.SubmissionID), zap.String("attempt_id", jobMsg.AttemptID))
	result, err := u.executor.Execute(ctx, outbound.ExecutionRequest{
		Language:           jobMsg.Language,
		SourceCode:         source,
		TestCases:          bundle.TestCases,
		StopOnFirstFailure: true,
		Limits: outbound.ExecutionLimits{
			TimeLimitMS:   metadata.TimeLimitMS,
			MemoryLimitKB: metadata.MemoryLimitKB,
		},
		TestcaseDataset: &outbound.TestcaseDatasetIdentity{
			ProblemID:       metadata.ProblemID,
			Version:         bundle.Version,
			DatasetChecksum: bundle.DatasetChecksum,
		},
	})
	if err != nil {
		return u.handleProcessingError(ctx, jobMsg, "execute submission", err)
	}
	level := zap.InfoLevel
	if result.Status == "SYSTEM_ERROR" {
		level = zap.ErrorLevel
	}
	logctx.FromAttempt(ctx, u.logger, jobMsg.AttemptID).Log(level, "Judge execution completed", zap.String("event", "judge.execution.completed"), zap.Int64("submission_id", jobMsg.SubmissionID), zap.String("attempt_id", jobMsg.AttemptID), zap.String("verdict", result.Status), zap.Float64("execution_duration_ms", float64(time.Since(started))/float64(time.Millisecond)))
	if metadata.JudgeMode != "" {
		sanitizeComponentResult(result)
	}
	sanitizeOfficialResult(result)
	result.TestcaseVersion = intPtr(bundle.Version)
	result.TestCount = intPtr(bundle.TestCount)
	result.DatasetChecksum = nonEmptyStringPtr(bundle.DatasetChecksum)

	if err := u.resultPublisher.PublishResult(ctx, jobMsg.SubmissionID, jobMsg.AttemptID, result); err != nil {
		u.metrics.Failure("result", "publish", "dependency")
		logctx.FromAttempt(ctx, u.logger, jobMsg.AttemptID).Error(
			"failed to publish judge result",
			zap.Int64("submission_id", jobMsg.SubmissionID),
			zap.Error(err),
		)
		return err
	}

	logctx.FromAttempt(ctx, u.logger, jobMsg.AttemptID).Info(
		"judge job completed",
		zap.Int64("submission_id", jobMsg.SubmissionID),
		zap.String("status", result.Status),
	)

	return nil
}

func intPtr(value int) *int {
	return &value
}

func nonEmptyStringPtr(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func (u *ProcessJudgeJobUseCase) handleProcessingError(
	ctx context.Context,
	jobMsg *judge.JobMessage,
	stage string,
	err error,
) error {
	if stage != "execute submission" {
		u.metrics.Failure("judge", "prepare", "dependency")
	}
	dependency, kind := "executor", "runtime"
	switch stage {
	case "fetch testcase metadata":
		dependency, kind = "problem-service", "transport"
	case "validate official execution limits":
		dependency, kind = "executor", "configuration"
	case "load official testcases":
		dependency, kind = "filesystem", "storage"
	}
	logctx.FromAttempt(ctx, u.logger, jobMsg.AttemptID).Error(
		"judge job processing failed",
		zap.Int64("submission_id", jobMsg.SubmissionID),
		zap.Int64("problem_id", jobMsg.ProblemID),
		zap.String("attempt_id", jobMsg.AttemptID),
		zap.String("stage", stage),
		zap.Bool("non_retryable", workerdomain.IsNonRetryable(err)),
		zap.Error(err), zap.String("dependency", dependency), zap.String("error_type", kind),
	)
	if !workerdomain.IsNonRetryable(err) {
		return err
	}

	errMsg := fmt.Sprintf("%s error: %v", stage, err)
	publicErrMsg := "The judge could not complete this submission."
	result := &outbound.ExecutionResult{
		Status:       "SYSTEM_ERROR",
		Error:        &errMsg,
		ErrorMessage: &publicErrMsg,
	}
	if pubErr := u.resultPublisher.PublishResult(ctx, jobMsg.SubmissionID, jobMsg.AttemptID, result); pubErr != nil {
		u.metrics.Failure("result", "publish", "dependency")
		logctx.FromAttempt(ctx, u.logger, jobMsg.AttemptID).Error("failed to publish non-retryable system error result", zap.Error(pubErr))
		return pubErr
	}
	return nil
}

func sanitizeOfficialResult(result *outbound.ExecutionResult) {
	if result == nil {
		return
	}
	for index := range result.TestCases {
		result.TestCases[index].Input = nil
		result.TestCases[index].ExpectedOutput = nil
	}
}

// Compiler and runtime text may echo private driver or official input bytes.
func sanitizeComponentResult(result *outbound.ExecutionResult) {
	result.CompileOutput = nil
	result.Diagnostics = nil
	result.ErrorMessage = nil
	if result.Error != nil {
		result.Error = nonEmptyStringPtr("component execution failed")
	}
	if result.Status == "COMPILATION_ERROR" {
		result.CompileOutput = nonEmptyStringPtr("Component compilation failed. Check the required function signatures.")
	}
	for i := range result.TestCases {
		tc := &result.TestCases[i]
		tc.Diagnostics = nil
		tc.ActualOutput = nil
		tc.Stderr = nil
	}
}
