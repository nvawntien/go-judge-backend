package quiz

import (
	"context"
	"testing"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/problem/internal/application/port/outbound"
)

type catalogFixture struct{ hidden bool }

func (f catalogFixture) GetSubmissionProblem(context.Context, int64) (outbound.SubmissionProblemMetadata, error) {
	return outbound.SubmissionProblemMetadata{ID: 42, Difficulty: "hard", Track: contenttrack.DSA, IsHidden: f.hidden}, nil
}
func (f catalogFixture) Current(_ context.Context, id string) (Snapshot, error) {
	return Snapshot{QuizID: id, Difficulty: "hard", Published: !f.hidden, Track: contenttrack.DSA}, nil
}
func TestPracticeCatalogRejectsHiddenAndNonCanonicalReferences(t *testing.T) {
	for _, hidden := range []bool{false, true} {
		f := catalogFixture{hidden: hidden}
		check := PracticeCatalog(f, f, nil)
		for _, tc := range []struct {
			kind, id string
			want     bool
		}{
			{"problem", "42", !hidden}, {"problem", "042", false}, {"problem", "43", false},
			{"quiz", "b2222222-2222-4222-8222-222222222222", !hidden}, {"quiz", "bad", false}, {"video", "42", false},
		} {
			ok, difficulty, err := check(context.Background(), tc.kind, tc.id, contenttrack.DSA, "")
			if accepted, leaked, e := check(context.Background(), tc.kind, tc.id, contenttrack.BeyondLeetcode, ""); e != nil || accepted || leaked != "" {
				t.Fatal("cross-track reference accepted")
			}
			if err != nil || ok != tc.want || (ok && difficulty != "hard") || (!ok && difficulty != "") {
				t.Fatalf("%s %s hidden=%t: %t %v", tc.kind, tc.id, hidden, ok, err)
			}
		}
	}
}

type reservedGrade struct{ calls int }

func (g *reservedGrade) ReservedDifficulty(_ context.Context, cid string, id int64) (string, error) {
	g.calls++
	if cid == "a1111111-1111-4111-8111-111111111111" && id == 42 {
		return "easy", nil
	}
	return "", nil
}

func TestReservedGradeNeverMakesAProblemAvailable(t *testing.T) {
	const cid = "a1111111-1111-4111-8111-111111111111"
	f := catalogFixture{hidden: true}
	grades := new(reservedGrade)
	check := PracticeCatalog(f, f, grades)
	for _, tc := range []struct {
		kind, id, contest string
		track             contenttrack.Track
		want              string
	}{
		{"problem", "42", "", contenttrack.DSA, ""},
		{"problem", "42", cid, contenttrack.DSA, ""},
		{"contest-problem", "42", cid, contenttrack.DSA, "easy"},
		{"contest-problem", "42", cid, contenttrack.BeyondLeetcode, ""},
		{"contest-problem", "42", "", contenttrack.DSA, ""},
		{"contest-problem", "43", cid, contenttrack.DSA, ""},
		{"contest-problem", "42", "a1111111-1111-4111-8111-111111111112", contenttrack.DSA, ""},
		{"contest-problem", "042", cid, contenttrack.DSA, ""},
	} {
		ok, grade, err := check(context.Background(), tc.kind, tc.id, tc.track, tc.contest)
		if ok || grade != tc.want || err != nil {
			t.Fatalf("%+v: %t %q %v", tc, ok, grade, err)
		}
	}
	if grades.calls != 3 {
		t.Fatal("malformed or wrong-track lookup reached storage")
	}
}
