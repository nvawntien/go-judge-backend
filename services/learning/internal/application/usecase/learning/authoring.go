package learning

import (
	"context"
	"errors"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/inbound"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

type service struct {
	design  bool
	store   outbound.LearningRepository
	catalog outbound.PracticeCatalog
}

func NewInteractiveService(store outbound.LearningRepository, catalog outbound.PracticeCatalog) (inbound.LearningUseCase, error) {
	if catalog == nil {
		return nil, errors.New("interactive practice catalog required")
	}
	return &service{store: store, catalog: catalog}, nil
}

func NewDesignService(store outbound.LearningRepository, catalog outbound.PracticeCatalog) (inbound.LearningUseCase, error) {
	if catalog == nil {
		return nil, errors.New("design practice catalog required")
	}
	return &service{store: store, catalog: catalog, design: true}, nil
}

func (s *service) validateItems(ctx context.Context, roadmap domain.Roadmap) error {
	if roadmap.Track == domain.SystemDesign && !s.design {
		return domain.ErrInvalid
	}
	if s.catalog == nil { // Schema 1 is the legacy reading-only runtime.
		return nil
	}
	seen := make(map[domain.Item]bool)
	for _, n := range roadmap.Nodes {
		for _, item := range n.Practice {
			if seen[item] {
				continue
			}
			track := roadmap.Track
			if track == domain.SystemDesign {
				if item.Kind == domain.Design {
					continue
				}
				track = contenttrack.BeyondLeetcode
			}
			ok, err := s.catalog.Available(ctx, item, track)
			if err != nil {
				return err
			}
			if !ok {
				return domain.ErrInvalid
			}
			seen[item] = true
		}
	}
	return nil
}

func NewService(store outbound.LearningRepository) inbound.LearningUseCase {
	return &service{store: store}
}

func roadmapFromDefinition(d dto.Definition, owner string) domain.Roadmap {
	return domain.Roadmap{ID: d.ID, Title: d.Title, OwnerID: owner, Track: d.Track, Published: d.Published, Nodes: d.Nodes}.Clone()
}
func (s *service) Create(ctx context.Context, a domain.Actor, d dto.Definition) error {
	if !a.Staff() {
		return domain.ErrForbidden
	}
	candidate := roadmapFromDefinition(d, a.UserID)
	if err := candidate.Validate(); err != nil {
		return err
	}
	if err := s.validateItems(ctx, candidate); err != nil {
		return err
	}
	return s.store.Transact(ctx, func(tx outbound.LearningTx) error {
		_, err := tx.Roadmap(d.ID)
		if err == nil {
			return domain.ErrConflict
		}
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		return tx.PutRoadmap(candidate)
	})
}
func (s *service) Update(ctx context.Context, a domain.Actor, d dto.Definition) error {
	if !a.Staff() {
		return domain.ErrForbidden
	}
	if s.catalog != nil {
		// Check ownership before contacting Problem and again under the write lock.
		current, err := s.ReadDefinition(ctx, a, d.ID)
		if err != nil {
			return err
		}
		candidate := roadmapFromDefinition(d, current.OwnerID)
		if err = candidate.Validate(); err != nil {
			return err
		}
		if err = s.validateItems(ctx, candidate); err != nil {
			return err
		}
	}
	return s.store.Transact(ctx, func(tx outbound.LearningTx) error {
		current, err := tx.Roadmap(d.ID)
		if err != nil {
			return err
		}
		if a.Role != rbac.RoleAdmin && current.OwnerID != a.UserID {
			return domain.ErrForbidden
		}
		candidate := roadmapFromDefinition(d, current.OwnerID)
		if err := candidate.Validate(); err != nil {
			return err
		}
		if candidate.Track != current.Track {
			return domain.ErrConflict
		}
		return tx.PutRoadmap(candidate)
	})
}
