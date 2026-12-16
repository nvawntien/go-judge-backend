package domain

import (
	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"strings"
	"time"
	"unicode/utf8"
)

const SystemDesign contenttrack.Track = "system-design"
const Design PracticeKind = "design"

// Keep the coding and event track allowlists closed. Design uses the same
// Premium entitlement as the paid quiz inventory.
func LearningTrack(t contenttrack.Track) bool { return t == SystemDesign || t.Valid() }
func LearningAccess(t contenttrack.Track, a Actor, now time.Time) contenttrack.Access {
	if t == SystemDesign {
		t = contenttrack.BeyondLeetcode
	}
	return contenttrack.TrackAccess(t, a.Role, a.PremiumUntil, now)
}

type Component struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	X     int    `json:"x"`
	Y     int    `json:"y"`
}
type Connection struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Label string `json:"label"`
}
type Drawing struct {
	Nodes       []Component  `json:"nodes"`
	Edges       []Connection `json:"edges"`
	Explanation string       `json:"explanation"`
}

func Text(s string, min, max int) bool {
	n := utf8.RuneCountInString(strings.TrimSpace(s))
	return n >= min && utf8.RuneCountInString(s) <= max && !strings.ContainsRune(s, 0) && utf8.ValidString(s)
}
func (b Drawing) Valid() bool {
	if len(b.Nodes) < 2 || len(b.Nodes) > 32 || len(b.Edges) > 96 || !Text(b.Explanation, 20, 6000) {
		return false
	}
	adj := map[string][]string{}
	for _, n := range b.Nodes {
		if _, ok := adj[n.ID]; ok || !validRoadmapIdentifier(n.ID) || !Text(n.Label, 1, 40) || n.X < 0 || n.Y < 0 || n.X > 840 || n.Y > 550 {
			return false
		}
		adj[n.ID] = nil
	}
	seen := map[[2]string]bool{}
	for _, e := range b.Edges {
		_, src := adj[e.From]
		_, dst := adj[e.To]
		k := [2]string{e.From, e.To}
		if !src || !dst || seen[k] || e.From == e.To || !Text(e.Label, 0, 48) {
			return false
		}
		seen[k] = true
		adj[e.From] = append(adj[e.From], e.To)
		adj[e.To] = append(adj[e.To], e.From)
	}
	// Data can flow both ways. Only weak connectivity is required.
	var visit func(string)
	visit = func(id string) {
		if next, ok := adj[id]; ok {
			delete(adj, id)
			for _, v := range next {
				visit(v)
			}
		}
	}
	visit(b.Nodes[0].ID)
	return len(adj) == 0
}

type Brief struct {
	Title     string   `json:"title"`
	Prompt    string   `json:"prompt"`
	Reference string   `json:"reference,omitempty"`
	Rubric    []string `json:"rubric"`
}

func ValidRubric(r []string) bool {
	if len(r) != 5 {
		return false
	}
	seen := map[string]bool{}
	for _, s := range r {
		k := strings.ToLower(strings.TrimSpace(s))
		if seen[k] || !Text(s, 3, 180) {
			return false
		}
		seen[k] = true
	}
	return true
}
func (p Brief) Valid() bool {
	return Text(p.Title, 4, 100) && Text(p.Prompt, 30, 4000) && Text(p.Reference, 30, 4000) && ValidRubric(p.Rubric)
}

type Grade struct {
	Scores   []int  `json:"scores"`
	Feedback string `json:"feedback"`
}

func (g Grade) Total() (int, error) {
	if len(g.Scores) != 5 || !Text(g.Feedback, 10, 2000) {
		return 0, ErrInvalid
	}
	total := 0
	for _, s := range g.Scores {
		if s < 0 || s > 20 {
			return 0, ErrInvalid
		}
		total += s
	}
	return total, nil
}

type Challenge struct {
	Own bool      `json:"own,omitempty"`
	ID  uuid.UUID `json:"id"`
	Brief
	Status   string `json:"status"`
	Author   string `json:"-"`
	Reviewer string `json:"-"`
	Reason   string `json:"reason,omitempty"`
}
type Answer struct {
	ID          uuid.UUID `json:"id"`
	ChallengeID uuid.UUID `json:"challenge_id"`
	Author      string    `json:"-"`
	Reviewer    string    `json:"-"`
	Drawing     Drawing   `json:"drawing"`
	Grade       *Grade    `json:"grade,omitempty"`
}
