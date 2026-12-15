package reviewlifecycle

import (
	"strings"
	"testing"
)

func TestCodingPrecheck(t *testing.T) {
	const id = "c1a37e76-6992-4690-99ab-51f5d1eae8d"
	uid := func(n string) string { return id + n }
	a := ReferenceAttempt{Binding: FrozenBinding{Kind: Problem, ReviewID: uid("1"), ContentID: uid("2"), RevisionID: uid("3"), DatasetID: uid("4"), ReferenceSolutionRevisionID: uid("5")}, AttemptID: uid("6"), SourceSHA256: strings.Repeat("a", 64), DatasetSHA256: strings.Repeat("b", 64), DatasetVersion: 1, TestCount: 2}
	first := ReferenceCase{1, "ACCEPTED"}
	second := ReferenceCase{2, "ACCEPTED"}
	for _, tc := range []struct {
		name, status string
		cases        []ReferenceCase
		target       State
	}{
		{"complete", "ACCEPTED", []ReferenceCase{first, second}, Pending},
		{"partial", "ACCEPTED", []ReferenceCase{first}, ""},
		{"duplicate", "ACCEPTED", []ReferenceCase{first, first}, ""},
		{"out of order", "ACCEPTED", []ReferenceCase{second, first}, ""},
		{"contradiction", "ACCEPTED", []ReferenceCase{first, {2, "WRONG_ANSWER"}}, ""},
		{"ignored failure", "ACCEPTED", []ReferenceCase{{1, "WRONG_ANSWER"}, second}, ""},
		{"unknown", "SYSTEM_ERROR", nil, ""},
		{"timeout", "", nil, ""},
		{"compile", "COMPILATION_ERROR", nil, PrecheckFailed},
		{"malformed compile", "COMPILATION_ERROR", []ReferenceCase{first}, ""},
		{"early stop", "WRONG_ANSWER", []ReferenceCase{{1, "WRONG_ANSWER"}}, PrecheckFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := a.PrecheckTarget(ReferenceResult{a, tc.status, tc.cases})
			if got != tc.target || (err != nil) != (tc.target == "") {
				t.Fatalf("state %q err %v", got, err)
			}
		})
	}
	for _, change := range []func(*ReferenceAttempt){
		func(b *ReferenceAttempt) { b.AttemptID = uid("7") },
		func(b *ReferenceAttempt) { b.Binding.ReferenceSolutionRevisionID = uid("8") },
		func(b *ReferenceAttempt) { b.Binding.RevisionID = uid("9") },
		func(b *ReferenceAttempt) { b.DatasetSHA256 = a.SourceSHA256 },
		func(b *ReferenceAttempt) { b.DatasetVersion++ },
		func(b *ReferenceAttempt) { b.SourceSHA256 = a.DatasetSHA256 },
	} {
		other := a
		change(&other)
		if got, err := a.PrecheckTarget(ReferenceResult{other, "ACCEPTED", []ReferenceCase{first, second}}); err != ErrConflict || got != "" {
			t.Fatal("accepted mismatched authority")
		}
	}
}
