package postgres

import (
	"context"
	"time"

	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// IntakeEmailReminder retains the Email worker's existing intake entry point.
func (s *EmailDeliveryCandidate) IntakeEmailReminder(ctx context.Context, input reminder.LogicalReminder, seen time.Time, d entity.Disposition) (entity.CommitResult, error) {
	if s == nil || !s.schema5 {
		return entity.CommitResult{}, domain.ErrUnapproved
	}
	return CommitReminderIntake(ctx, s.Primary, input, seen, d, 3)
}
