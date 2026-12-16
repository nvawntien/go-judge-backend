package learning

import (
	"context"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

// Authorization clocks are trusted dependencies, evaluated only in the owning
// transaction callback after outbound.LearningRepository has acquired its consistency lock.
func (s *service) accessible(tx outbound.LearningTx, a domain.Actor, id string, now func() time.Time) (domain.Roadmap, contenttrack.Access, error) {
	if !a.Valid() {
		return domain.Roadmap{}, contenttrack.Denied, domain.ErrForbidden
	}
	r, err := tx.Roadmap(id)
	if err != nil {
		return domain.Roadmap{}, contenttrack.Denied, err
	}
	access := domain.LearningAccess(r.Track, a, now())
	if r.Track == domain.SystemDesign && !s.design || !r.Published || access == contenttrack.Denied {
		return domain.Roadmap{}, contenttrack.Denied, domain.ErrNotFound
	}
	// Treat invalid stored definitions as errors rather than leaking partial data.
	if err := r.Validate(); err != nil {
		return domain.Roadmap{}, contenttrack.Denied, err
	}
	return r, access, nil
}
func personal(tx outbound.LearningTx, a domain.Actor, r domain.Roadmap) (domain.Progress, map[domain.Item]bool, error) {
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
func project(r domain.Roadmap, access contenttrack.Access, p domain.Progress, solved map[domain.Item]bool) dto.RoadmapView {
	status := domain.Evaluate(r, p, solved)
	view := dto.RoadmapView{ID: r.ID, Title: r.Title, Track: r.Track, Access: access, Followed: p.Followed, Completed: status.Completed, Total: len(r.Nodes), Nodes: make([]dto.NodeView, len(r.Nodes))}
	for i, n := range r.Nodes {
		np := status.Nodes[i]
		summary := dto.NodeSummary{ID: n.ID, Title: n.Title, Prerequisites: append([]string(nil), n.Prerequisites...), ReadingDone: np.ReadingDone, SolvedPractice: np.Solved, TotalPractice: np.Total, Complete: np.Complete, Eligible: np.Eligible, Locked: access != contenttrack.Full || !np.Eligible}
		view.Nodes[i] = dto.NodeView{NodeSummary: summary}
		if !summary.Locked {
			view.Nodes[i].Content = &dto.Sections{Reading: n.Reading, Practice: append([]domain.Item(nil), n.Practice...), Resources: append([]domain.Resource(nil), n.Resources...)}
		}
		if n.ID == status.NextID {
			next := summary
			next.Prerequisites = append([]string(nil), summary.Prerequisites...)
			view.Next = &next
		}
	}
	return view
}
func (s *service) read(tx outbound.LearningTx, a domain.Actor, id string, now func() time.Time) (dto.RoadmapView, error) {
	r, access, err := s.accessible(tx, a, id, now)
	if err != nil {
		return dto.RoadmapView{}, err
	}
	p, solved, err := personal(tx, a, r)
	if err != nil {
		return dto.RoadmapView{}, err
	}
	return project(r, access, p, solved), nil
}
func (s *service) Read(ctx context.Context, a domain.Actor, id string, now func() time.Time) (dto.RoadmapView, error) {
	var view dto.RoadmapView
	err := s.store.Transact(ctx, func(tx outbound.LearningTx) error { var err error; view, err = s.read(tx, a, id, now); return err })
	if err != nil {
		return dto.RoadmapView{}, err
	}
	return view, nil
}
func (s *service) ReadNode(ctx context.Context, a domain.Actor, roadmapID, nodeID string, now func() time.Time) (dto.NodeView, error) {
	view, err := s.Read(ctx, a, roadmapID, now)
	if err != nil {
		return dto.NodeView{}, err
	}
	for _, n := range view.Nodes {
		if n.ID == nodeID {
			return n, nil
		}
	}
	return dto.NodeView{}, domain.ErrNotFound
}
