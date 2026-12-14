package learning

import (
	"context"
	"errors"
	"go-judge-system/services/learning/internal/application/port/inbound"

	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

type service struct{ store outbound.LearningRepository }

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
