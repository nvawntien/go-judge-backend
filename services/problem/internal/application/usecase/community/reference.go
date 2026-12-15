package community

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/judge"
	"go-judge-system/services/problem/internal/application/port/outbound"
	d "go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type ReferenceStore interface {
	CodingCompletionStore
	outbound.ReferenceDispatches
	ClaimedReference(context.Context, string) (judge.ReferenceBinding, *CodingReceipt, error)
}

type ReferenceDownloads interface {
	GetPresignedURL(context.Context, string, time.Duration) (string, error)
}

// ReferenceExecution is exclusively for the authenticated Judge transport.
type ReferenceExecution struct {
	Store     ReferenceStore
	Downloads ReferenceDownloads
}

func (u ReferenceExecution) Claim(ctx context.Context) (*outbound.FrozenReference, string, error) {
	if u.Store == nil || u.Downloads == nil {
		return nil, "", d.ErrUnavailable
	}
	ref, err := u.Store.ClaimReference(ctx)
	if err != nil || ref == nil {
		return nil, "", err
	}
	remaining := time.Until(time.UnixMilli(ref.Binding.DeadlineUnixMillis))
	if remaining < time.Second || remaining > 30*time.Second {
		return nil, "", d.ErrUnavailable
	}
	url, err := u.Downloads.GetPresignedURL(ctx, ref.ObjectKey, remaining)
	if err != nil || url == "" {
		return nil, "", d.ErrUnavailable
	}
	return ref, url, nil
}

func referenceCheck(b judge.ReferenceBinding) CodingCheck {
	// Deterministic operation IDs for the existing command ledger. No new
	// identity is minted on a duplicate or after an uncertain commit.
	id := func(purpose string) string {
		return uuid.NewSHA1(uuid.NameSpaceOID, []byte("astracode:reference-v1:"+purpose+":"+b.AttemptID)).String()
	}
	return CodingCheck{CommandID: id("seal"), PrecheckID: id("receipt"), AuthorID: b.AuthorID,
		Attempt: d.ReferenceAttempt{Binding: d.FrozenBinding{Kind: d.Problem, ReviewID: b.ReviewID, ContentID: b.ContentID, RevisionID: b.RevisionID, DatasetID: b.DatasetID, ReferenceSolutionRevisionID: b.SolutionID},
			AttemptID: b.AttemptID, SourceSHA256: b.SourceSHA256, DatasetSHA256: b.DatasetSHA256, DatasetVersion: int(b.Version), TestCount: int(b.TestCount)}}
}

// The private RPC supplies only verdicts. Reconstruct the full attempt from
// primary storage and validate the digest before accepting any observation.
func (u ReferenceExecution) resolve(ctx context.Context, out judge.ReferenceOutcome) (CodingCheck, CodingReceipt, bool, error) {
	var in CodingCheck
	var empty CodingReceipt
	if !validID(out.AttemptID) {
		return in, empty, false, d.ErrInvalid
	}
	if u.Store == nil {
		return in, empty, false, d.ErrUnavailable
	}
	b, old, err := u.Store.ClaimedReference(ctx, out.AttemptID)
	if err != nil {
		return in, empty, false, err
	}
	if out.Validate(b) != nil {
		return in, empty, false, d.ErrConflict
	}
	in = referenceCheck(b)
	result := d.ReferenceResult{Attempt: in.Attempt, Status: out.Status}
	for i, status := range out.Cases {
		result.Cases = append(result.Cases, d.ReferenceCase{Index: i + 1, Status: status})
	}
	target, err := in.Attempt.PrecheckTarget(result)
	if err != nil {
		return in, empty, false, err
	}
	receipt := CodingReceipt{Attempt: in.Attempt, Verdict: out.Status, Executed: len(out.Cases), Target: target}
	if old != nil && *old != receipt {
		return in, empty, false, d.ErrConflict
	}
	return in, receipt, old != nil, nil
}

func (u ReferenceExecution) Confirm(ctx context.Context, out judge.ReferenceOutcome) (bool, error) {
	_, _, ok, err := u.resolve(ctx, out)
	return ok, err
}

func (u ReferenceExecution) Seal(ctx context.Context, out judge.ReferenceOutcome) error {
	in, receipt, done, err := u.resolve(ctx, out)
	if err != nil || done {
		return err
	}
	if _, err = u.Store.CommitCodingCompletion(ctx, in, CodingPrecheckEvidence{receipt: receipt}); err != nil {
		return err
	}
	// A concurrent different verdict may have won this exact command.
	confirmed, err := u.Confirm(ctx, out)
	if err != nil {
		return err
	}
	if !confirmed {
		return d.ErrCommitUncertain
	}
	return nil
}
