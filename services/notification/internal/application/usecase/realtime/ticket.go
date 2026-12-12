package realtime

import (
	"context"
	"time"

	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain/auth"
)

// IssuedTicket holds the credential and its exclusive admission expiry.
type IssuedTicket struct {
	Value     string
	ExpiresAt time.Time
}

// TicketService binds Notification ticket issuance and verification to the shared
// session policy and an injected clock.
type TicketService struct {
	tickets     *auth.Tickets
	clock       outbound.Clock
	revocations auth.Revocations
}

func NewTicketService(tickets *auth.Tickets, clock outbound.Clock, revocations auth.Revocations) *TicketService {
	return &TicketService{tickets: tickets, clock: clock, revocations: revocations}
}

func (s *TicketService) Issue(ctx context.Context, actor auth.Actor) (IssuedTicket, error) {
	now := s.clock.Now()
	value, err := s.tickets.Issue(ctx, actor, now, s.revocations)
	if err != nil {
		return IssuedTicket{}, err
	}

	// Match the shared ticket's whole-second expiry using the same clock sample.
	expiresAt := min(now.Add(time.Minute).Unix(), actor.SessionEXP)
	return IssuedTicket{Value: value, ExpiresAt: time.Unix(expiresAt, 0).UTC()}, nil
}

// Verify returns the actor bound to the ticket. It accepts no caller-selected owner.
func (s *TicketService) Verify(ctx context.Context, value string) (auth.Actor, error) {
	return s.tickets.Parse(ctx, value, s.clock.Now(), s.revocations)
}
