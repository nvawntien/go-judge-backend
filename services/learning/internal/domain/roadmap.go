// Package domain contains Learning's flat roadmap and progress rules.
package domain

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"go-judge-system/pkg/contenttrack"
)

var ErrInvalid = errors.New("invalid roadmap definition")

// Roadmap and node IDs are bounded single URL path segments. External practice
// identifiers and ownership identifiers retain their separate validation rules.
var roadmapIdentifier = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func validRoadmapIdentifier(id string) bool {
	return len(id) <= 64 && roadmapIdentifier.MatchString(id)
}

type PracticeKind string

const (
	Problem PracticeKind = "problem"
	Quiz    PracticeKind = "quiz"
)

// Item identity includes kind: problem and quiz identifiers need not be disjoint.
type Item struct {
	Kind PracticeKind
	ID   string
}

func (i Item) Valid() bool { return (i.Kind == Problem || i.Kind == Quiz) && nonempty(i.ID) }

type Resource struct{ Title, URL string }
type Node struct {
	ID, Title     string
	Prerequisites []string
	Reading       string
	Practice      []Item
	Resources     []Resource
}
type Roadmap struct {
	ID, Title, OwnerID string
	Track              contenttrack.Track
	Published          bool
	Nodes              []Node
}

// Validate checks the whole candidate before any authoring write. Slice order is
// the stable recommendation order; a topological order is not required of authors.
func (r Roadmap) Validate() error {
	invalid := func(why string) error { return fmt.Errorf("%w: %s", ErrInvalid, why) }
	if !validRoadmapIdentifier(r.ID) || !nonempty(r.Title) || !nonempty(r.OwnerID) || !LearningTrack(r.Track) || len(r.Nodes) == 0 {
		return invalid("identity, track or nodes")
	}
	nodes := make(map[string]Node, len(r.Nodes))
	for _, n := range r.Nodes {
		if !validRoadmapIdentifier(n.ID) || !nonempty(n.Title) || !nonempty(n.Reading) {
			return invalid("node identity or reading")
		}
		if _, exists := nodes[n.ID]; exists {
			return invalid("duplicate node")
		}
		nodes[n.ID] = n
		items := map[Item]bool{}
		for _, item := range n.Practice {
			valid := item.Valid()
			if r.Track == SystemDesign {
				valid = (item.Kind == Quiz && valid) || (item.Kind == Design && canonicalActivityID(item.ID))
			}
			if !valid || items[item] {
				return invalid("invalid or duplicate practice item")
			}
			items[item] = true
		}
		for _, resource := range n.Resources {
			u, err := url.Parse(resource.URL)
			if err != nil || !nonempty(resource.Title) || u.Hostname() == "" || u.User != nil || u.Opaque != "" || (u.Scheme != "http" && u.Scheme != "https") {
				return invalid("resource must be an external HTTP(S) link")
			}
		}
	}
	for _, n := range r.Nodes {
		seen := map[string]bool{}
		for _, id := range n.Prerequisites {
			if _, exists := nodes[id]; !exists || id == n.ID || seen[id] {
				return invalid("missing, self or duplicate prerequisite")
			}
			seen[id] = true
		}
	}
	state := map[string]uint8{}
	var visit func(string) bool
	visit = func(id string) bool {
		if state[id] == 1 {
			return false
		}
		if state[id] == 2 {
			return true
		}
		state[id] = 1
		for _, pre := range nodes[id].Prerequisites {
			if !visit(pre) {
				return false
			}
		}
		state[id] = 2
		return true
	}
	for _, n := range r.Nodes {
		if !visit(n.ID) {
			return invalid("cyclic prerequisites")
		}
	}
	return nil
}
func nonempty(s string) bool { return strings.TrimSpace(s) != "" }

// Clone detaches all mutable slices before crossing an application port.
func (r Roadmap) Clone() Roadmap {
	r.Nodes = append([]Node(nil), r.Nodes...)
	for i := range r.Nodes {
		n := &r.Nodes[i]
		n.Prerequisites = append([]string(nil), n.Prerequisites...)
		n.Practice = append([]Item(nil), n.Practice...)
		n.Resources = append([]Resource(nil), n.Resources...)
	}
	return r
}
