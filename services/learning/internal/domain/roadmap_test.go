package domain

import (
	"errors"
	"go-judge-system/pkg/contenttrack"
	"strings"
	"testing"
)

func fixture() Roadmap {
	return Roadmap{ID: "r", Title: "DSA", OwnerID: "staff", Track: contenttrack.DSA, Nodes: []Node{
		{ID: "a", Title: "A", Reading: "read A", Practice: []Item{{Problem, "same"}, {Quiz, "same"}}, Resources: []Resource{{"Guide", "https://example.org/guide"}}},
		{ID: "b", Title: "B", Reading: "read B", Prerequisites: []string{"a"}, Practice: []Item{{Problem, "same"}}},
	}}
}
func TestValidateRoadmap(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*Roadmap)
	}{
		{"missing identity", func(r *Roadmap) { r.ID = " " }},
		{"unsupported track", func(r *Roadmap) { r.Track = "system-design" }},
		{"empty nodes", func(r *Roadmap) { r.Nodes = nil }},
		{"duplicate node", func(r *Roadmap) { r.Nodes[1].ID = "a" }},
		{"empty reading", func(r *Roadmap) { r.Nodes[0].Reading = " " }},
		{"missing prerequisite", func(r *Roadmap) { r.Nodes[1].Prerequisites = []string{"missing"} }},
		{"self prerequisite", func(r *Roadmap) { r.Nodes[0].Prerequisites = []string{"a"} }},
		{"duplicate prerequisite", func(r *Roadmap) { r.Nodes[1].Prerequisites = []string{"a", "a"} }},
		{"cycle", func(r *Roadmap) { r.Nodes[0].Prerequisites = []string{"b"} }},
		{"unsupported practice kind", func(r *Roadmap) { r.Nodes[0].Practice[0].Kind = "reading" }},
		{"empty practice ID", func(r *Roadmap) { r.Nodes[0].Practice[0].ID = " " }},
		{"duplicate practice", func(r *Roadmap) { r.Nodes[0].Practice = append(r.Nodes[0].Practice, r.Nodes[0].Practice[0]) }},
		{"embedded resource", func(r *Roadmap) { r.Nodes[0].Resources[0].URL = "data:text/plain,secret" }},
		{"relative resource", func(r *Roadmap) { r.Nodes[0].Resources[0].URL = "/local" }},
		{"credential resource", func(r *Roadmap) { r.Nodes[0].Resources[0].URL = "https://secret:secret@example.org" }},
		{"bad URL", func(r *Roadmap) { r.Nodes[0].Resources[0].URL = "https://%" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := fixture()
			tc.mutate(&r)
			if err := r.Validate(); !errors.Is(err, ErrInvalid) {
				t.Fatalf("got %v", err)
			}
		})
	}
	if err := fixture().Validate(); err != nil {
		t.Fatal(err)
	}
	r := fixture()
	r.Nodes[0], r.Nodes[1] = r.Nodes[1], r.Nodes[0]
	if err := r.Validate(); err != nil {
		t.Fatal("author order need not be topological", err)
	}
}
func TestCloneDetachesDefinition(t *testing.T) {
	r := fixture()
	c := r.Clone()
	c.Nodes[0].Practice[0].ID = "other"
	c.Nodes[0].Resources[0].URL = "other"
	c.Nodes[1].Prerequisites[0] = "other"
	if r.Nodes[0].Practice[0].ID != "same" || r.Nodes[0].Resources[0].URL != "https://example.org/guide" || r.Nodes[1].Prerequisites[0] != "a" {
		t.Fatal("clone changed original")
	}
}

func TestRoadmapAndNodeIdentifiers(t *testing.T) {
	invalid := []string{"", "a/b", "..", "a..b", "%2F", "a%20b", " ", " a", "a ", "a b", "a\tb", "a\nb", "a\n", "é", "路", strings.Repeat("a", 65), "-a", "_a"}
	valid := []string{"a", "Z", "0", "Roadmap_01-Test", strings.Repeat("a", 64)}
	for _, field := range []string{"roadmap", "node"} {
		for _, group := range []struct {
			ids   []string
			valid bool
		}{{invalid, false}, {valid, true}} {
			for _, id := range group.ids {
				t.Run(field+"/"+id, func(t *testing.T) {
					r := fixture()
					if field == "roadmap" {
						r.ID = id
					} else {
						r.Nodes[0].ID = id
						r.Nodes[1].Prerequisites = []string{id}
					}
					err := r.Validate()
					if group.valid && err != nil {
						t.Fatal(err)
					}
					if !group.valid && !errors.Is(err, ErrInvalid) {
						t.Fatalf("got %v, want ErrInvalid", err)
					}
				})
			}
		}
	}
}

func TestIdentifierRuleDoesNotRestrictExternalIdentities(t *testing.T) {
	r := fixture()
	r.OwnerID = "550e8400-e29b-41d4-a716-446655440000"
	r.Nodes[0].Practice = []Item{{Problem, "external/é.%20 id"}, {Quiz, strings.Repeat("q", 65)}}
	if err := r.Validate(); err != nil {
		t.Fatal(err)
	}
}
