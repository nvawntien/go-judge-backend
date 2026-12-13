package email

import (
	"context"
	"time"

	"go-judge-system/services/notification/internal/domain/entity"
)

// SendReminder uses only the authorized start time. Titles, account data and
// premium content never enter the template. Send retains the durable launch gate.
func (c Controller) SendReminder(ctx context.Context, decision entity.ReminderDecision) (Result, error) {
	return c.Send(ctx, decision, "AstraCode contest reminder", "Your contest starts at "+decision.Binding.StartsAt.UTC().Format(time.RFC3339)+".\n")
}
