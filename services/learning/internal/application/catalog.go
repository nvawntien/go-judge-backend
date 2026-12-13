package application

import (
	"context"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/domain"
)

// CatalogItem deliberately has no private sections, even for entitled staff.
// Opening a node remains a separate read with its own current access checks.
type CatalogItem struct {
	ID, Title        string
	Track            contenttrack.Track
	Access           contenttrack.Access
	Followed         bool
	Completed, Total int
	Nodes            []NodeSummary
	Next             *NodeSummary `json:",omitempty"`
}

type CatalogPage struct {
	Items      []CatalogItem
	NextCursor string
}

// Catalog pages published definitions using the last returned ID as an exclusive
// cursor. Entitlement affects the summary's access/lock state, not visibility of
// supported published roadmap structure. The clock and actor are trusted inputs.
func (s *Service) Catalog(ctx context.Context, a Actor, track contenttrack.Track, after string, limit int, now func() time.Time) (CatalogPage, error) {
	if !a.valid() {
		return CatalogPage{}, ErrForbidden
	}
	if (track != "" && !track.Valid()) || limit < 1 || limit > 50 {
		return CatalogPage{}, domain.ErrInvalid
	}
	var page CatalogPage
	err := s.store.Transact(ctx, func(tx Tx) error {
		rows, err := tx.PublishedRoadmaps(after, track, limit+1)
		if err != nil {
			return err
		}
		page = CatalogPage{Items: make([]CatalogItem, 0, limit)}
		if len(rows) > limit {
			rows = rows[:limit]
			page.NextCursor = rows[len(rows)-1].ID
		}
		for _, r := range rows {
			access := contenttrack.TrackAccess(r.Track, a.Role, a.PremiumUntil, now())
			if !r.Published || access == contenttrack.Denied {
				return ErrNotFound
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
			item := CatalogItem{ID: view.ID, Title: view.Title, Track: view.Track, Access: view.Access,
				Followed: view.Followed, Completed: view.Completed, Total: view.Total,
				Nodes: make([]NodeSummary, len(view.Nodes)), Next: view.Next}
			for i, n := range view.Nodes {
				item.Nodes[i] = n.NodeSummary
			}
			page.Items = append(page.Items, item)
		}
		return nil
	})
	if err != nil {
		return CatalogPage{}, err
	}
	return page, nil
}

// ReadDefinition is the explicit staff authoring path. Publication and premium
// entitlement do not restrict the owner or Admin editing an unpublished draft.
func (s *Service) ReadDefinition(ctx context.Context, a Actor, id string) (domain.Roadmap, error) {
	if !a.staff() {
		return domain.Roadmap{}, ErrForbidden
	}
	var result domain.Roadmap
	err := s.store.Transact(ctx, func(tx Tx) error {
		r, err := tx.Roadmap(id)
		if err != nil {
			return err
		}
		if a.Role != rbac.RoleAdmin && r.OwnerID != a.UserID {
			return ErrForbidden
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
