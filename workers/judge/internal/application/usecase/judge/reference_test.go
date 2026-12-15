package judge

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	contract "go-judge-system/pkg/judge"
	"go-judge-system/workers/judge/internal/application/dispatch"
	"go-judge-system/workers/judge/internal/application/port/outbound"
)

type referenceFixture struct {
	claim                        outbound.ReferenceClaim
	bundle                       outbound.OfficialTestCaseBundle
	result                       outbound.ExecutionResult
	sealed                       contract.ReferenceOutcome
	calls, seals, reads, resolve int
	lost                         bool
}

func (f *referenceFixture) Claim(context.Context) (*outbound.ReferenceClaim, error) {
	return &f.claim, nil
}
func (f *referenceFixture) Seal(_ context.Context, result contract.ReferenceOutcome) error {
	f.seals++
	f.sealed = result
	if f.lost {
		return context.DeadlineExceeded
	}
	return nil
}
func (f *referenceFixture) Confirm(ctx context.Context, r contract.ReferenceOutcome) (bool, error) {
	deadline, ok := ctx.Deadline()
	if !ok || time.Until(deadline) > 2*time.Second {
		panic("unbounded resolution")
	}
	f.reads++
	return f.resolve == f.reads && r.AttemptID == f.sealed.AttemptID, nil
}
func (f *referenceFixture) Load(context.Context, outbound.ProblemTestCaseMetadata) (outbound.OfficialTestCaseBundle, error) {
	return f.bundle, nil
}
func (f *referenceFixture) Execute(_ context.Context, req outbound.ExecutionRequest) (*outbound.ExecutionResult, error) {
	f.calls++
	if !req.StopOnFirstFailure || req.TestcaseDataset == nil || req.TestcaseDataset.DatasetChecksum != f.bundle.DatasetChecksum || req.Limits.TimeLimitMS != 1000 {
		return nil, errors.New("invalid execution")
	}
	return &f.result, nil
}
func newReferenceFixture() *referenceFixture {
	id := func(i int) string { return fmt.Sprintf("4e08a094-3d77-4a48-a80d-%012d", i) }
	private := "synthetic private"
	b := contract.ReferenceBinding{Policy: contract.ReferencePolicy, CommandID: id(1), AuthorID: id(2), ContentID: id(3), ReviewID: id(4), RevisionID: id(5), DatasetID: id(6), SolutionID: id(7), AttemptID: id(8), ProblemID: 1, SourceSHA256: fmt.Sprintf("%x", sha256.Sum256([]byte(private))), DatasetSHA256: strings.Repeat("b", 64), Language: "GO", Version: 1, TestCount: 1, TimeLimitMS: 1000, MemoryLimitKB: 131072, DeadlineUnixMillis: time.Now().Add(15 * time.Second).UnixMilli()}
	digest, err := b.Digest()
	if err != nil {
		panic(err)
	}
	return &referenceFixture{
		claim:  outbound.ReferenceClaim{Binding: b, BindingSHA256: digest, Source: private, DownloadURL: "https://example.invalid/frozen"},
		bundle: outbound.OfficialTestCaseBundle{Version: 1, TestCount: 1, DatasetChecksum: b.DatasetSHA256, TestCases: []outbound.ExecutionTestCase{{Index: 1, Kind: "official", ExpectedOutput: &private}}},
		result: outbound.ExecutionResult{Status: "ACCEPTED", CompileOutput: &private, TestCases: []outbound.TestCaseResult{{Index: 1, Status: "ACCEPTED", ExpectedOutput: &private, ActualOutput: &private}}},
	}
}
func TestReferenceBoundaries(t *testing.T) {
	for name, mutate := range map[string]func(*referenceFixture){
		"source":   func(f *referenceFixture) { f.claim.Source += "!" },
		"checksum": func(f *referenceFixture) { f.bundle.DatasetChecksum = strings.Repeat("a", 64) },
		"version":  func(f *referenceFixture) { f.bundle.Version++ },
		"count":    func(f *referenceFixture) { f.bundle.TestCases = nil },
		"deadline": func(f *referenceFixture) {
			f.claim.Binding.DeadlineUnixMillis = time.Now().Add(-time.Second).UnixMilli()
		},
		"policy":     func(f *referenceFixture) { f.claim.Binding.Policy = "unknown" },
		"rebound":    func(f *referenceFixture) { f.claim.Binding.ProblemID++ },
		"unofficial": func(f *referenceFixture) { f.bundle.TestCases[0].Kind = "sample" },
	} {
		t.Run(name, func(t *testing.T) {
			f := newReferenceFixture()
			mutate(f)
			pool := dispatch.New(1)
			_, err := NewReferences(f, f, f, pool).ProcessOne(context.Background())
			if !errors.Is(err, ErrUnresolved) || f.calls != 0 || f.seals != 0 {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if !pool.Acquire(ctx, true) {
				t.Fatal("leaked slot")
			}
			pool.Release()
		})
	}
	for _, status := range []string{"SYSTEM_ERROR", "private output", "WRONG_ANSWER"} {
		f := newReferenceFixture()
		f.result.Status = status
		if _, err := NewReferences(f, f, f, dispatch.New(1)).ProcessOne(context.Background()); err != ErrUnresolved || f.seals != 0 || f.calls != 1 {
			t.Fatal("invalid verdict", err)
		}
	}
}
func TestReferenceRecoveryOnlyReads(t *testing.T) {
	for _, n := range []int{0, 1, 3} {
		f := newReferenceFixture()
		f.lost = true
		f.resolve = n
		ok, err := NewReferences(f, f, f, dispatch.New(1)).ProcessOne(context.Background())
		if !ok || (err != nil) != (n == 0) || f.calls != 1 || f.seals != 1 || f.reads != map[int]int{0: 3, 1: 1, 3: 3}[n] || strings.Contains(fmt.Sprint(f.sealed), "private") {
			t.Fatal(n, err)
		}
	}
}
