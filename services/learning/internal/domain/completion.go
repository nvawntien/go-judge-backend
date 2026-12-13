package domain

import "strings"

// NodeKey resolves to one immutable UUID in Learning storage.
type NodeKey struct{ RoadmapID, NodeID string }

// NewCompletions takes one user's current marks, qualified facts and previously
// recorded completions. History suppresses duplicates only. It never satisfies
// a prerequisite. The caller records the returned keys in the owning write.
func NewCompletions(r Roadmap, p Progress, solved map[Item]bool, recorded map[NodeKey]bool) ([]NodeKey, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	if !r.Published {
		return nil, nil
	}
	status := Evaluate(r, p, solved)
	index := make(map[string]int, len(r.Nodes))
	for i, n := range r.Nodes {
		index[n.ID] = i
	}
	var result []NodeKey
	ready := make(map[string]bool)
	// Walk all branches in prerequisite order, even for reverse-authored DAGs.
	var visit func(string) bool
	visit = func(id string) bool {
		if ok, seen := ready[id]; seen {
			return ok
		}
		i := index[id]
		ready[id] = false
		if !status.Nodes[i].Complete {
			return false
		}
		for _, pre := range r.Nodes[i].Prerequisites {
			if !visit(pre) {
				return false
			}
		}
		ready[id] = true
		key := NodeKey{r.ID, id}
		if !recorded[key] {
			result = append(result, key)
		}
		return true
	}
	for _, n := range r.Nodes {
		visit(n.ID)
	}
	return result, nil
}

// ValidateNodeRevision compares validated definitions. Readings are Markdown:
// preserve internal whitespace, ignoring only surrounding blank lines and CRLF.
// Titles, supplementary links and display order do not change requirements.
func ValidateNodeRevision(old, next Roadmap, retired map[NodeKey]bool) error {
	if old.ID != next.ID {
		return ErrInvalid
	}
	if err := next.Validate(); err != nil {
		return err
	}
	prior := make(map[string]Node)
	for _, n := range old.Nodes {
		prior[n.ID] = n
	}
	reading := func(s string) string { return strings.Trim(strings.ReplaceAll(s, "\r\n", "\n"), "\n") }
	for _, n := range next.Nodes {
		if retired[NodeKey{next.ID, n.ID}] {
			return ErrInvalid
		}
		if prev, ok := prior[n.ID]; ok && (reading(prev.Reading) != reading(n.Reading) || !sameRequirements(prev.Practice, n.Practice) || !sameRequirements(prev.Prerequisites, n.Prerequisites)) {
			return ErrInvalid
		}
	}
	return nil
}

func sameRequirements[T comparable](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[T]bool, len(a))
	for _, v := range a {
		seen[v] = true
	}
	for _, v := range b {
		if !seen[v] {
			return false
		}
	}
	return true
}
