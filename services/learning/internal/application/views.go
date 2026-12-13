package application

import (
	"context"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/domain"
)

// Summary contains only explicitly safe structure and personal progress. Never
// add reading bodies, practice identities or resource links to this projection.
type NodeSummary struct {
	ID, Title                     string
	Prerequisites                 []string
	ReadingDone                   bool
	SolvedPractice, TotalPractice int
	Complete, Eligible, Locked    bool
}
type Sections struct {
	Reading   string
	Practice  []domain.Item
	Resources []domain.Resource
}
type NodeView struct {
	NodeSummary
	Content *Sections `json:",omitempty"`
}
type RoadmapView struct {
	ID, Title        string
	Track            contenttrack.Track
	Access           contenttrack.Access
	Followed         bool
	Completed, Total int
	Nodes            []NodeView
	Next             *NodeSummary `json:",omitempty"`
}

// Authorization clocks are trusted dependencies, evaluated only in the owning
// transaction callback after Store has acquired its consistency lock.
func accessible(tx Tx, a Actor, id string, now func() time.Time) (domain.Roadmap, contenttrack.Access, error) {
	if !a.valid() {
		return domain.Roadmap{}, contenttrack.Denied, ErrForbidden
	}
	r, err := tx.Roadmap(id)
	if err != nil {
		return domain.Roadmap{}, contenttrack.Denied, err
	}
	access := contenttrack.TrackAccess(r.Track, a.Role, a.PremiumUntil, now())
	if !r.Published || access == contenttrack.Denied {
		return domain.Roadmap{}, contenttrack.Denied, ErrNotFound
	}
	// Treat invalid stored definitions as errors rather than leaking partial data.
	if err := r.Validate(); err != nil {
		return domain.Roadmap{}, contenttrack.Denied, err
	}
	return r, access, nil
}
func personal(tx Tx, a Actor, r domain.Roadmap) (domain.Progress, map[domain.Item]bool, error) {
	if a.UserID == "" {
		return domain.Progress{}, nil, nil
	}
	p, err := tx.Progress(a.UserID, r.ID)
	if err != nil {
		return domain.Progress{}, nil, err
	}
	solved, err := tx.Solved(a.UserID)
	return p, solved, err
}
func project(r domain.Roadmap, access contenttrack.Access, p domain.Progress, solved map[domain.Item]bool) RoadmapView {
	status := domain.Evaluate(r, p, solved)
	view := RoadmapView{ID: r.ID, Title: r.Title, Track: r.Track, Access: access, Followed: p.Followed, Completed: status.Completed, Total: len(r.Nodes), Nodes: make([]NodeView, len(r.Nodes))}
	for i, n := range r.Nodes {
		np := status.Nodes[i]
		summary := NodeSummary{ID: n.ID, Title: n.Title, Prerequisites: append([]string(nil), n.Prerequisites...), ReadingDone: np.ReadingDone, SolvedPractice: np.Solved, TotalPractice: np.Total, Complete: np.Complete, Eligible: np.Eligible, Locked: access != contenttrack.Full || !np.Eligible}
		view.Nodes[i] = NodeView{NodeSummary: summary}
		if !summary.Locked {
			view.Nodes[i].Content = &Sections{Reading: n.Reading, Practice: append([]domain.Item(nil), n.Practice...), Resources: append([]domain.Resource(nil), n.Resources...)}
		}
		if n.ID == status.NextID {
			next := summary
			next.Prerequisites = append([]string(nil), summary.Prerequisites...)
			view.Next = &next
		}
	}
	return view
}
func read(tx Tx, a Actor, id string, now func() time.Time) (RoadmapView, error) {
	r, access, err := accessible(tx, a, id, now)
	if err != nil {
		return RoadmapView{}, err
	}
	p, solved, err := personal(tx, a, r)
	if err != nil {
		return RoadmapView{}, err
	}
	return project(r, access, p, solved), nil
}
func (s *Service) Read(ctx context.Context, a Actor, id string, now func() time.Time) (RoadmapView, error) {
	var view RoadmapView
	err := s.store.Transact(ctx, func(tx Tx) error { var err error; view, err = read(tx, a, id, now); return err })
	if err != nil {
		return RoadmapView{}, err
	}
	return view, nil
}
func (s *Service) ReadNode(ctx context.Context, a Actor, roadmapID, nodeID string, now func() time.Time) (NodeView, error) {
	view, err := s.Read(ctx, a, roadmapID, now)
	if err != nil {
		return NodeView{}, err
	}
	for _, n := range view.Nodes {
		if n.ID == nodeID {
			return n, nil
		}
	}
	return NodeView{}, ErrNotFound
}
