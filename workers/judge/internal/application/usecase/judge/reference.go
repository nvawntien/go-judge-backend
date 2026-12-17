package judge

import (
	"context"
	"errors"
	"time"

	contract "go-judge-system/pkg/judge"
	"go-judge-system/workers/judge/internal/application/dispatch"
	"go-judge-system/workers/judge/internal/application/port/outbound"
)

var ErrUnresolved = errors.New("reference execution unresolved")

type References struct {
	authority outbound.ReferenceAuthority
	loader    outbound.OfficialTestCaseLoader
	executor  outbound.CodeExecutor
	pool      *dispatch.Pool
}

func NewReferences(authority outbound.ReferenceAuthority, loader outbound.OfficialTestCaseLoader, executor outbound.CodeExecutor, pool *dispatch.Pool) *References {
	return &References{authority, loader, executor, pool}
}

// ProcessOne handles at most one irreversible claim. No failure permits
// replaying execution. Only an identical durable result can settle uncertainty.
func (r *References) ProcessOne(ctx context.Context) (bool, error) {
	if r == nil || r.pool == nil || r.authority == nil || r.loader == nil || r.executor == nil || ctx.Err() != nil {
		return false, ErrUnresolved
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	claim, err := r.authority.Claim(ctx)
	if err != nil {
		return false, ErrUnresolved
	}
	if claim == nil {
		return false, nil
	}
	b := claim.Binding
	end := time.UnixMilli(b.DeadlineUnixMillis)
	if end.After(time.Now().Add(30*time.Second)) || !end.After(time.Now()) {
		return true, ErrUnresolved
	}
	ctx, stop := context.WithDeadline(ctx, end)
	defer stop()
	out, err := r.execute(ctx, claim)
	if err != nil || ctx.Err() != nil {
		return true, ErrUnresolved
	}
	write, done := context.WithTimeout(ctx, 2*time.Second)
	err = r.authority.Seal(write, out)
	done()
	if err == nil {
		return true, nil
	}
	for i := 0; i < 3 && ctx.Err() == nil; i++ {
		read, finish := context.WithTimeout(ctx, 2*time.Second)
		confirmed, err := r.authority.Confirm(read, out)
		finish()
		if err == nil && confirmed {
			return true, nil
		}
	}
	return true, ErrUnresolved
}

func (r *References) execute(ctx context.Context, c *outbound.ReferenceClaim) (contract.ReferenceOutcome, error) {
	var empty contract.ReferenceOutcome
	b := c.Binding
	digest, err := b.Digest()
	if err != nil || digest != c.BindingSHA256 || !b.MatchesSource(c.Source) || c.DownloadURL == "" || !r.pool.Acquire(ctx, false) {
		return empty, ErrUnresolved
	}
	defer r.pool.Release()
	meta := outbound.ProblemTestCaseMetadata{ProblemID: b.ProblemID, ZipDownloadURL: c.DownloadURL, TestCount: int(b.TestCount), Version: int(b.Version), TimeLimitMS: b.TimeLimitMS, MemoryLimitKB: b.MemoryLimitKB}
	bundle, err := r.loader.Load(ctx, meta)
	if err != nil || bundle.Version != meta.Version || bundle.TestCount != meta.TestCount || len(bundle.TestCases) != meta.TestCount || bundle.DatasetChecksum != b.DatasetSHA256 {
		return empty, ErrUnresolved
	}
	for i, tc := range bundle.TestCases {
		if tc.Index != i+1 || tc.Kind != "official" || tc.ExpectedOutput == nil {
			return empty, ErrUnresolved
		}
	}
	if ctx.Err() != nil {
		return empty, ErrUnresolved
	}
	result, err := r.executor.Execute(ctx, outbound.ExecutionRequest{
		Language: b.Language, SourceCode: c.Source, TestCases: bundle.TestCases, StopOnFirstFailure: true,
		Limits:          outbound.ExecutionLimits{TimeLimitMS: b.TimeLimitMS, MemoryLimitKB: b.MemoryLimitKB},
		TestcaseDataset: &outbound.TestcaseDatasetIdentity{ProblemID: b.ProblemID, Version: bundle.Version, DatasetChecksum: bundle.DatasetChecksum},
	})
	if err != nil || result == nil || ctx.Err() != nil || result.Error != nil {
		return empty, ErrUnresolved
	}
	out := contract.ReferenceOutcome{AttemptID: b.AttemptID, BindingSHA256: digest, Status: result.Status}
	for i, tc := range result.TestCases {
		if tc.Index != i+1 {
			return empty, ErrUnresolved
		}
		out.Cases = append(out.Cases, tc.Status)
	}
	if out.Validate(b) != nil {
		return empty, ErrUnresolved
	}
	return out, nil
}
