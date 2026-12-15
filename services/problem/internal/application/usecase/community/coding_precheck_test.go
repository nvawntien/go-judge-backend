package community

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	d "go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type referenceReader func(context.Context, string) (d.ReferenceResult, error)

func (r referenceReader) ReadReferenceResult(ctx context.Context, id string) (d.ReferenceResult, error) {
	return r(ctx, id)
}

func TestReferenceAuthorityRequired(t *testing.T) {
	a := d.ReferenceAttempt{Binding: d.FrozenBinding{Kind: d.Problem, ReviewID: uuid.NewString(), ContentID: uuid.NewString(), RevisionID: uuid.NewString(), DatasetID: uuid.NewString(), ReferenceSolutionRevisionID: uuid.NewString()}, AttemptID: uuid.NewString(), DatasetSHA256: strings.Repeat("a", 64), SourceSHA256: strings.Repeat("b", 64), TestCount: 1, DatasetVersion: 2}
	for _, scenario := range []string{"passed", "failure", "cancel", "different", "incomplete", "invalid"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			input := a
			if scenario == "invalid" {
				input.SourceSHA256 = ""
			}
			reader := referenceReader(func(_ context.Context, id string) (d.ReferenceResult, error) {
				if id != a.AttemptID || scenario == "invalid" {
					t.Fatal("unexpected authority call")
				}
				result := d.ReferenceResult{Attempt: a, Status: "ACCEPTED", Cases: []d.ReferenceCase{{Index: 1, Status: "ACCEPTED"}}}
				switch scenario {
				case "failure":
					return result, errors.New("private diagnostics")
				case "cancel":
					cancel()
				case "different":
					result.Attempt.AttemptID = uuid.NewString()
				case "incomplete":
					result.Cases = nil
				}
				return result, nil
			})
			got, err := ObserveCodingPrecheck(ctx, reader, input)
			if scenario == "passed" {
				if err != nil || got.Receipt().Attempt != a || got.Receipt().Target != d.Pending || got.Receipt().Executed != 1 || got.Receipt().Verdict != "ACCEPTED" {
					t.Fatalf("missing complete observation %v", err)
				}
				return
			}
			want := map[string]error{"failure": d.ErrUnavailable, "cancel": context.Canceled, "different": d.ErrConflict, "incomplete": d.ErrUnavailable, "invalid": d.ErrInvalid}[scenario]
			if err != want || got != (CodingPrecheckEvidence{}) {
				t.Fatalf("invalid evidence: %v", err)
			}
		})
	}
}
