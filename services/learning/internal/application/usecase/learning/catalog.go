package learning

import (
	"context"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

// Catalog pages published definitions using the last returned ID as an exclusive
// cursor. Entitlement affects the summary's access/lock state, not visibility of
// supported published roadmap structure. The clock and actor are trusted inputs.
func (s *service) Catalog(ctx context.Context, a domain.Actor, track contenttrack.Track, after string, limit int, now func() time.Time) (dto.CatalogPage, error) {
	if !a.Valid() {
		return dto.CatalogPage{}, domain.ErrForbidden
	}
	if track == domain.SystemDesign && !s.design || (track != "" && !domain.LearningTrack(track)) || limit < 1 || limit > 50 {
		return dto.CatalogPage{}, domain.ErrInvalid
	}
	var page dto.CatalogPage
	err := s.store.Transact(ctx, func(tx outbound.LearningTx) error {
		rows, err := tx.PublishedRoadmaps(after, track, limit+1)
		if err != nil {
			return err
		}
		page = dto.CatalogPage{Items: make([]dto.CatalogItem, 0, limit)}
		if len(rows) > limit {
			rows = rows[:limit]
			page.NextCursor = rows[len(rows)-1].ID
		}
		for _, r := range rows {
			access := domain.LearningAccess(r.Track, a, now())
			if r.Track == domain.SystemDesign && !s.design || !r.Published || access == contenttrack.Denied {
				return domain.ErrNotFound
			}
			if err := r.Validate(); err != nil {
				return err
			}
			p, solved, err := personal(tx, a, r)
			if err != nil {
				return err
			}
			// Use the same evaluation and summaries as node reads; copy only the safe
			// projection into a type that cannot carry Content.
			view := project(r, access, p, solved)
			item := dto.CatalogItem{ID: view.ID, Title: view.Title, Track: view.Track, Access: view.Access,
				Followed: view.Followed, Completed: view.Completed, Total: view.Total,
				Nodes: make([]dto.NodeSummary, len(view.Nodes)), Next: view.Next}
			for i, n := range view.Nodes {
				item.Nodes[i] = n.NodeSummary
			}
			page.Items = append(page.Items, item)
		}
		return nil
	})
	if err != nil {
		return dto.CatalogPage{}, err
	}
	return page, nil
}

// ReadDefinition is the explicit staff authoring path. Publication and premium
// entitlement do not restrict the owner or Admin editing an unpublished draft.
func (s *service) ReadDefinition(ctx context.Context, a domain.Actor, id string) (domain.Roadmap, error) {
	if !a.Staff() {
		return domain.Roadmap{}, domain.ErrForbidden
	}
	var result domain.Roadmap
	err := s.store.Transact(ctx, func(tx outbound.LearningTx) error {
		r, err := tx.Roadmap(id)
		if err != nil {
			return err
		}
		if r.Track == domain.SystemDesign && !s.design {
			return domain.ErrNotFound
		}
		if a.Role != rbac.RoleAdmin && r.OwnerID != a.UserID {
			return domain.ErrForbidden
		}
		if err := r.Validate(); err != nil {
			return err
		}
		result = r.Clone()
		return nil
	})
	if err != nil {
		return domain.Roadmap{}, err
	}
	return result, nil
}
