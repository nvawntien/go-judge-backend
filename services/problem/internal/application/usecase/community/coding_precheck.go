package community

import (
	"context"

	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// CodingPrecheckEvidence contains only facts needed for decision and replay.
type CodingPrecheckEvidence struct{ receipt CodingReceipt }

// Receipt returns a copy. A transport cannot construct trusted evidence by
// decoding a client-supplied verdict or modifying the returned fields.
func (e CodingPrecheckEvidence) Receipt() CodingReceipt { return e.receipt }

type CodingReceipt struct {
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
	return CodingPrecheckEvidence{receipt: CodingReceipt{Attempt: a, Verdict: result.Status, Executed: len(result.Cases), Target: state}}, nil
}

// CodingCheck is issued by the owning review process, never by an HTTP caller.
type CodingCheck struct {
	CommandID, PrecheckID, AuthorID string
	Attempt                         reviewlifecycle.ReferenceAttempt
}

type CodingCompletionStore interface {
	FindCodingCompletion(context.Context, CodingCheck) (reviewlifecycle.Outcome, bool, error)
	CommitCodingCompletion(context.Context, CodingCheck, CodingPrecheckEvidence) (reviewlifecycle.Outcome, error)
}

func CompleteCodingPrecheck(ctx context.Context, store CodingCompletionStore, reader outbound.ReferenceAuthority, in CodingCheck) (reviewlifecycle.Outcome, error) {
	var empty reviewlifecycle.Outcome
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	if !validID(in.CommandID) || !validID(in.PrecheckID) || !validID(in.AuthorID) || in.Attempt.Validate() != nil {
		return empty, reviewlifecycle.ErrInvalid
	}
	if store == nil {
		return empty, reviewlifecycle.ErrUnavailable
	}
	out, found, err := store.FindCodingCompletion(ctx, in)
	if err != nil {
		return empty, err
	}
	if !found {
		evidence, err := ObserveCodingPrecheck(ctx, reader, in.Attempt)
		if err != nil {
			return empty, err
		}
		out, err = store.CommitCodingCompletion(ctx, in, evidence)
		if err != nil {
			return empty, err
		}
	}
	if out.ID != in.PrecheckID || ctx.Err() != nil {
		return empty, reviewlifecycle.ErrCommitUncertain
	}
	return out, nil
}
