package email

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// SyntheticPremium sends only to reserved test domains through an isolated sink.
type SyntheticPremium struct {
	Store      outbound.PremiumMailStore
	Recipients outbound.EmailRecipientResolver
	Authority  outbound.PremiumAuthority
	Transport  outbound.MailTransport
	Clock      entity.Clock
	Owner      uuid.UUID
}

func (s SyntheticPremium) Once(ctx context.Context) (bool, error) {
	if s.Store == nil || s.Recipients == nil || s.Authority == nil || s.Transport == nil || s.Clock == nil || s.Owner == uuid.Nil {
		return false, domain.ErrUnapproved
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	p, found, err := s.Store.Pending(ctx)
	if err != nil || !found {
		return false, err
	}
	f := entity.Fence{DeliveryID: p.InboxID, AttemptID: uuid.New(), OwnerID: s.Owner, Generation: 1}
	recipient, err := s.Recipients.ResolveCurrent(ctx, p.RecipientID)
	if err != nil {
		return false, domain.ErrUnavailable
	}
	address := recipient.Address
	allowed := recipient.Eligible && validMailbox(address) && (strings.HasSuffix(address, "@example.test") || strings.HasSuffix(address, "@example.invalid")) && p.EligibleAt(s.Clock.Now())
	if allowed {
		allowed, err = s.Authority.CheckPremium(ctx, p.RecipientID, p.TermID, p.Notice, p.ExpiresAt)
		if err != nil {
			return false, domain.ErrUnavailable
		}
	}
	admitted, err := s.Store.Admit(ctx, p, f, allowed)
	if err != nil {
		return false, domain.ErrUnavailable
	}
	if !allowed || !admitted {
		return false, nil
	}
	if p.Kind() != entity.PremiumExpired {
		var stop context.CancelFunc
		ctx, stop = context.WithDeadline(ctx, p.ExpiresAt)
		defer stop()
	}
	if ctx.Err() != nil || !p.EligibleAt(s.Clock.Now()) {
		return false, domain.ErrDeadline
	}
	// Admission can wait behind preference updates. Revalidate the owner
	// evidence after the commit and never reuse the right on uncertainty.
	current, err := s.Recipients.ResolveCurrent(ctx, p.RecipientID)
	if err != nil {
		return false, domain.ErrUnavailable
	}
	if !current.Eligible || current.Address != address {
		return false, nil
	}
	valid, err := s.Authority.CheckPremium(ctx, p.RecipientID, p.TermID, p.Notice, p.ExpiresAt)
	if err != nil {
		return false, domain.ErrUnavailable
	}
	if !valid || ctx.Err() != nil || !p.EligibleAt(s.Clock.Now()) {
		return false, nil
	}
	msg := outbound.TransientMessage{To: address, Subject: "AstraCode Premium"}
	switch p.Kind() {
	case entity.PremiumGranted:
		msg.Body = "Your Premium membership is active."
	case entity.PremiumExpiring:
		msg.Body = "Your Premium membership expires soon."
	case entity.PremiumExpired:
		msg.Body = "Your Premium membership has expired."
	default:
		return false, domain.ErrUnapproved
	}
	result, sendErr := s.Transport.SendBounded(ctx, f, msg)
	outcome := result.Outcome
	if !outcome.ValidFor(entity.Email) || outcome == entity.NotStarted || (!result.CleanupJoined && outcome != entity.RelayAccepted) {
		outcome = entity.Indeterminate
	}
	record, end := context.WithTimeout(context.WithoutCancel(ctx), time.Second)
	defer end()
	if s.Store.Finish(record, f, outcome) != nil || sendErr != nil || outcome != entity.RelayAccepted {
		return false, domain.ErrUnavailable
	}
	return true, nil
}
