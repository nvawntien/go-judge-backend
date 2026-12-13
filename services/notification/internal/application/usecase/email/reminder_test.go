package email

import (
	"context"
	"testing"
	"time"

	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain/entity"
)

func TestReminderTemplateUsesGrantedUTCStartAndCurrentRecipient(t *testing.T) {
	now := time.Now()
	c, s, _ := controller(now, entity.RelayAccepted, true, nil)
	// The wire binding may carry an equivalent offset; prose must be unambiguous UTC.
	s.decision.Binding.StartsAt = s.decision.Binding.StartsAt.In(time.FixedZone("fixture", 7*60*60))
	var sent outbound.TransientMessage
	c.Transport = transportFunc(func(_ context.Context, _ entity.Fence, message outbound.TransientMessage) (outbound.MailOutcome, error) {
		sent = message
		return outbound.MailOutcome{Outcome: entity.RelayAccepted, CleanupJoined: true}, nil
	})
	result, err := c.SendReminder(context.Background(), s.decision)
	if err != nil || !result.Durable || result.Evidence.Outcome != entity.RelayAccepted {
		t.Fatal("reminder failed to retain durable dispatch semantics", err)
	}
	if sent.To != "synthetic@example.invalid" || sent.Subject != "AstraCode contest reminder" || sent.Body != "Your contest starts at "+s.decision.Binding.StartsAt.UTC().Format(time.RFC3339)+".\n" {
		t.Fatal("reminder template did not preserve current recipient and granted UTC start")
	}
}
