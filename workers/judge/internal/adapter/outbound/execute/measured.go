package execute

import (
	"context"
	"go-judge-system/pkg/metrics"
	"go-judge-system/workers/judge/internal/application/port/outbound"
)

type measuredExecutor struct {
	next     *GoJudgeClient
	registry *metrics.Registry
}

// NewMeasuredCodeExecutor observes the shared overall executor boundary used by
// both official jobs and Run Code, without counting compiler/testcase RPCs twice.
func NewMeasuredCodeExecutor(next *GoJudgeClient, registry *metrics.Registry) outbound.CodeExecutor {
	return &measuredExecutor{next, registry}
}
func (e *measuredExecutor) Execute(ctx context.Context, request outbound.ExecutionRequest) (result *outbound.ExecutionResult, err error) {
	finish := e.registry.BeginJudge()
	defer func() {
		verdict := "SYSTEM_ERROR"
		if err == nil && result != nil {
			verdict = result.Status
		}
		finish(verdict)
	}()
	return e.next.Execute(ctx, request)
}
