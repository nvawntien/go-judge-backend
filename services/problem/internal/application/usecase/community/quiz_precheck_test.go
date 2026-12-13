package community

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

func TestQuizStructuralPrecheckIsBoundAndContainsNoPrivatePayload(t *testing.T) {
	_, lookup, _, _, _ := fixture(reviewlifecycle.Quiz)
	binding := lookup.review.Binding
	revision, err := reviewlifecycle.NewQuizRevision(binding.RevisionID, binding.ContentID, 1, "dsa", "PRIVATE QUESTION", []string{"one", "two", "three", "four"}, 2, "PRIVATE EXPLANATION")
	if err != nil {
		t.Fatal(err)
	}
	attempt := uuid.NewString()
	result, err := QuizStructuralPrecheck(attempt, binding, revision)
	if err != nil || result.AttemptID != attempt || result.Binding != binding || result.ValidatorRevision != reviewlifecycle.QuizValidatorRevision {
		t.Fatal(result, err)
	}
	raw, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "PRIVATE") || strings.Contains(string(raw), "CorrectOption") || strings.Contains(string(raw), "Explanation") {
		t.Fatal("precheck leaked private payload", string(raw))
	}
	for _, scenario := range []string{"zero attempt", "zero payload", "other revision", "other content", "other validator", "problem kind"} {
		t.Run(scenario, func(t *testing.T) {
			a, b, r := attempt, binding, revision
			want := reviewlifecycle.ErrInvalid
			switch scenario {
			case "zero attempt":
				a = "00000000-0000-0000-0000-000000000000"
			case "zero payload":
				r = reviewlifecycle.QuizRevision{}
			case "other revision":
				b.RevisionID = uuid.NewString()
				want = reviewlifecycle.ErrConflict
			case "other content":
				b.ContentID = uuid.NewString()
				want = reviewlifecycle.ErrConflict
			case "other validator":
				b.ValidatorRevision = "other"
			case "problem kind":
				b.Kind = reviewlifecycle.Problem
				b.ValidatorRevision = ""
				b.DatasetID = uuid.NewString()
				b.ReferenceSolutionRevisionID = uuid.NewString()
			}
			got, err := QuizStructuralPrecheck(a, b, r)
			if !errors.Is(err, want) || got != (QuizPrecheckEvidence{}) {
				t.Fatal(got, err)
			}
		})
	}
}
