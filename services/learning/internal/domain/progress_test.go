package domain

import "testing"

func TestCompletionAllPracticeKindsAndReading(t *testing.T) {
	r := fixture()
	p := Progress{ReadingDone: map[string]bool{"a": true}}
	solved := map[Item]bool{{Problem, "same"}: true}
	s := Evaluate(r, p, solved)
	if s.Nodes[0].Complete || s.Nodes[0].Solved != 1 || s.Nodes[0].Total != 2 || s.Nodes[1].Eligible || s.NextID != "a" {
		t.Fatalf("partial: %+v", s)
	}
	solved[Item{Quiz, "same"}] = true
	s = Evaluate(r, p, solved)
	if !s.Nodes[0].Complete || !s.Nodes[1].Eligible || s.Nodes[1].Solved != 1 || s.Nodes[1].Complete || s.NextID != "b" {
		t.Fatalf("mixed and reused: %+v", s)
	}
	p.ReadingDone["b"] = true
	s = Evaluate(r, p, solved)
	if s.Completed != 2 || s.NextID != "" {
		t.Fatalf("finish: %+v", s)
	}
	if Evaluate(r, Progress{}, solved).Nodes[0].Complete {
		t.Fatal("practice alone completed node")
	}
	if Evaluate(r, Progress{}, nil).Completed != 0 {
		t.Fatal("progress leaked across users")
	}
}
func TestRecommendationAllPrerequisitesStableOrder(t *testing.T) {
	r := fixture()
	r.Nodes = []Node{
		{ID: "join", Title: "Join", Reading: "read", Prerequisites: []string{"left", "right"}},
		{ID: "right", Title: "Right", Reading: "read"},
		{ID: "left", Title: "Left", Reading: "read"},
	}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		marks    map[string]bool
		next     string
		complete int
	}{
		{nil, "right", 0},
		{map[string]bool{"left": true}, "right", 1},
		{map[string]bool{"right": true}, "left", 1},
		{map[string]bool{"left": true, "right": true}, "join", 2},
		{map[string]bool{"left": true, "right": true, "join": true}, "", 3},
	} {
		for range 10 {
			s := Evaluate(r, Progress{ReadingDone: tc.marks}, nil)
			if s.NextID != tc.next || s.Completed != tc.complete {
				t.Fatalf("got %+v want next %s, complete %d", s, tc.next, tc.complete)
			}
		}
	}
}
