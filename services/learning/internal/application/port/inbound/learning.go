package inbound

import (
	"context"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/domain"
)

type LearningUseCase interface {
	Create(context.Context, domain.Actor, dto.Definition) error
	Update(context.Context, domain.Actor, dto.Definition) error
	Read(context.Context, domain.Actor, string, func() time.Time) (dto.RoadmapView, error)
	ReadNode(context.Context, domain.Actor, string, string, func() time.Time) (dto.NodeView, error)
	Catalog(context.Context, domain.Actor, contenttrack.Track, string, int, func() time.Time) (dto.CatalogPage, error)
	ReadDefinition(context.Context, domain.Actor, string) (domain.Roadmap, error)
	Follow(context.Context, domain.Actor, string, bool, func() time.Time) error
	MarkReading(context.Context, domain.Actor, string, string, func() time.Time) error
	Continue(context.Context, domain.Actor, func() time.Time) ([]dto.RoadmapView, error)
	Templates(context.Context, domain.Actor) ([]dto.Definition, error)
}

type PracticeUseCase interface {
	ApplySolved(context.Context, string, domain.Item) error
	Consume(context.Context, dto.Evidence) error
	Confirm(context.Context, dto.Evidence) error
}
