package quiz

import (
	"context"
	"testing"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/problem/internal/application/port/outbound"
)

type catalogFixture struct{ hidden bool }

func (f catalogFixture) GetSubmissionProblem(context.Context, int64) (outbound.SubmissionProblemMetadata, error) {
	return outbound.SubmissionProblemMetadata{ID: 42, Track: contenttrack.DSA, IsHidden: f.hidden}, nil
}
func (f catalogFixture) Current(_ context.Context, id string) (Snapshot, error) {
	return Snapshot{QuizID: id, Published: !f.hidden, Track: contenttrack.DSA}, nil
}
func TestPracticeCatalogRejectsHiddenAndNonCanonicalReferences(t *testing.T) {
	for _, hidden := range []bool{false, true} {
		f := catalogFixture{hidden: hidden}
		check := PracticeCatalog(f, f)
		for _, tc := range []struct {
			kind, id string
			want     bool
		}{
			{"problem", "42", !hidden}, {"problem", "042", false}, {"problem", "43", false},
			{"quiz", "b2222222-2222-4222-8222-222222222222", !hidden}, {"quiz", "bad", false}, {"video", "42", false},
		} {
			ok, err := check(context.Background(), tc.kind, tc.id, contenttrack.DSA)
			if accepted, e := check(context.Background(), tc.kind, tc.id, contenttrack.BeyondLeetcode); e != nil || accepted {
				t.Fatal("cross-track reference accepted")
			}
			if err != nil || ok != tc.want {
				t.Fatalf("%s %s hidden=%t: %t %v", tc.kind, tc.id, hidden, ok, err)
			}
		}
	}
}
