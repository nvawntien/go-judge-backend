package content

import (
	"reflect"
	"testing"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/domain"
)

func TestTemplatesValidateAsUnpublishedReadingOnly(t *testing.T) {
	templates := Templates()
	if len(templates) != 3 {
		t.Fatalf("got %d templates", len(templates))
	}
	expected := []struct {
		id    string
		track contenttrack.Track
		nodes []string
	}{
		{"dsa-foundations", contenttrack.DSA, []string{"arrays", "hashmaps", "two-pointers", "binary-search"}},
		{"os-basics", contenttrack.BeyondLeetcode, []string{"processes-and-threads", "virtual-memory", "synchronization"}},
		{"data-structures", contenttrack.DSA, []string{"arrays-strings", "linked-lists", "stack-queue", "trees"}},
	}
	for i, d := range templates {
		t.Run(d.ID, func(t *testing.T) {
			if d.ID != expected[i].id || d.Track != expected[i].track || d.Published {
				t.Fatalf("unexpected template metadata: %s %s published=%v", d.ID, d.Track, d.Published)
			}
			if len(d.Nodes) != len(expected[i].nodes) {
				t.Fatalf("unexpected node count: %d", len(d.Nodes))
			}
			reading := map[string]bool{}
			for j, n := range d.Nodes {
				if n.ID != expected[i].nodes[j] {
					t.Fatalf("unexpected node ID/order: %s", n.ID)
				}
				if len(n.Practice) != 0 {
					t.Fatal("template invented live practice references")
				}
				reading[n.ID] = true
			}
			// Owner is supplied only to validate the authored shape. The real Create
			// use case obtains ownership from the verified staff actor, never content.
			r := domain.Roadmap{ID: d.ID, Title: d.Title, OwnerID: "validation-only-staff", Track: d.Track, Published: d.Published, Nodes: d.Nodes}
			if err := r.Validate(); err != nil {
				t.Fatal(err)
			}
			status := domain.Evaluate(r, domain.Progress{}, nil)
			if status.NextID != d.Nodes[0].ID || status.Completed != 0 {
				t.Fatal("unexpected initial graph progression")
			}
			status = domain.Evaluate(r, domain.Progress{ReadingDone: reading}, nil)
			if status.Completed != len(d.Nodes) || status.NextID != "" {
				t.Fatal("reading-only template requires nonexistent practice")
			}
		})
	}
}
func TestTemplatesReturnDetachedDrafts(t *testing.T) {
	original := Templates()
	drafts := Templates()
	for i := range drafts {
		drafts[i].Title = "edited draft"
		drafts[i].Published = true
		for j := range drafts[i].Nodes {
			node := &drafts[i].Nodes[j]
			node.Title = "edited node"
			node.Reading = "edited reading"
			if len(node.Prerequisites) > 0 {
				node.Prerequisites[0] = "edited prerequisite"
			}
			node.Practice = append(node.Practice, domain.Item{Kind: domain.Problem, ID: "test-only-not-live"})
			node.Resources = append(node.Resources, domain.Resource{Title: "test", URL: "https://example.org"})
		}
	}
	if !reflect.DeepEqual(original, Templates()) {
		t.Fatal("editing a draft changed later templates")
	}
	if !reflect.DeepEqual(original, Templates()) {
		t.Fatal("template order or content is nondeterministic")
	}
}
