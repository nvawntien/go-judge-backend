package learning

import (
	"context"

	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/inbound"
	"go-judge-system/services/learning/internal/content"
	"go-judge-system/services/learning/internal/domain"
)

var _ inbound.LearningUseCase = (*service)(nil)
var _ inbound.PracticeUseCase = (*practiceProjection)(nil)

// Templates exposes detached authoring drafts only to verified staff.
func (s *service) Templates(ctx context.Context, a domain.Actor) ([]dto.Definition, error) {
	if !a.Staff() {
		return nil, domain.ErrForbidden
	}
	return content.Templates(), nil
}
