package domain

import (
	"slices"
	"testing"
)

func TestCompletionTransitions(t *testing.T) {
	r := fixture()
	p := Progress{ReadingDone: map[string]bool{"a": true, "b": true, "c": true}}
	facts := map[Item]bool{{Problem, "same"}: true}
	history := map[NodeKey]bool{}
	check := func(want ...NodeKey) {
		t.Helper()
		got, err := NewCompletions(r, p, facts, history)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("got %v %v want %v", got, err, want)
		}
	}
	r.Nodes = append(r.Nodes, Node{ID: "c", Title: "C", Reading: "third", Prerequisites: []string{"b"}})
	slices.Reverse(r.Nodes)
	r.Published = true
	check() // missing quiz blocks even the indirectly dependent reading
	facts[Item{Quiz, "same"}] = true
	a, b, c := NodeKey{"r", "a"}, NodeKey{"r", "b"}, NodeKey{"r", "c"}
	check(a, b, c)
	for _, k := range []NodeKey{a, b, c} {
		history[k] = true
	}
	check()
	r.ID = "second"
	p.ReadingDone["a"] = false
	history[NodeKey{"second", "a"}] = true
	check() // prior credit cannot bypass current prerequisites
	delete(history, NodeKey{"second", "a"})
	p.ReadingDone["a"] = true
	r.Published = false
	check()
	r.Published = true
	check(NodeKey{"second", "a"}, NodeKey{"second", "b"}, NodeKey{"second", "c"})
}

func TestRevisionIdentity(t *testing.T) {
	old := fixture()
	next := old.Clone()
	next.Published = true
	next.Nodes[0].Title = "edited"
	next.Nodes[0].Resources = nil
	next.Nodes[0].Reading += "\r\n"
	slices.Reverse(next.Nodes[0].Practice)
	if err := ValidateNodeRevision(old, next, nil); err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func(*Node){
		func(n *Node) { n.Reading = "different exercise" },
		func(n *Node) { n.Practice = nil },
		func(n *Node) { n.Prerequisites = nil },
	} {
		changed := old.Clone()
		edit(&changed.Nodes[1])
		if ValidateNodeRevision(old, changed, nil) == nil {
			t.Fatal("accepted changed requirement")
		}
		changed.Nodes[1].ID = "fresh"
		if err := ValidateNodeRevision(old, changed, nil); err != nil {
			t.Fatal(err)
		}
	}
	next.Nodes = next.Nodes[:1]
	if err := ValidateNodeRevision(old, next, nil); err != nil {
		t.Fatal(err)
	}
	key := NodeKey{"r", "b"}
	retired := map[NodeKey]bool{key: true}
	if ValidateNodeRevision(next, old, retired) == nil {
		t.Fatal("retired ID reused")
	}
	if !retired[key] {
		t.Fatal("retirement lost")
	}
	if err := ValidateNodeRevision(next, old, map[NodeKey]bool{{"other", "b"}: true}); err != nil {
		t.Fatal(err)
	}
}
