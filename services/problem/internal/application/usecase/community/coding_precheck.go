package community

import (
	"context"

	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// CodingPrecheckEvidence contains only facts needed for decision and replay.
type CodingPrecheckEvidence struct {
	Attempt  reviewlifecycle.ReferenceAttempt
	Verdict  string
	Executed int
	Target   reviewlifecycle.State
}

// ObserveCodingPrecheck runs before the owning transaction. The writer must
// recheck the immutable dispatch and current review under lock at commit.
func ObserveCodingPrecheck(ctx context.Context, reader outbound.ReferenceAuthority, a reviewlifecycle.ReferenceAttempt) (CodingPrecheckEvidence, error) {
	var empty CodingPrecheckEvidence
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if err := a.Validate(); err != nil {
		return empty, err
	}
	if reader == nil {
		return empty, reviewlifecycle.ErrUnavailable
	}
	result, err := reader.ReadReferenceResult(ctx, a.AttemptID)
	if ctx.Err() != nil {
		return empty, ctx.Err()
	}
	if err != nil {
		return empty, reviewlifecycle.ErrUnavailable
	}
	state, err := a.PrecheckTarget(result)
	if err != nil {
		return empty, err
	}
	return CodingPrecheckEvidence{Attempt: a, Verdict: result.Status, Executed: len(result.Cases), Target: state}, nil
}
