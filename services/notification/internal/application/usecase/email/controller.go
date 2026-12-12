// Package email coordinates one durable email attempt. It contains no SMTP credentials,
// transport implementation, scheduling loop or production composition.
package email

import (
	"context"
	"errors"
	"net/mail"
	"strings"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// Controller is dormant until composed with a separately accepted physically fenced
// transport. A database intent is not proof of physical sender fencing.
type Controller struct {
	Store      outbound.DeliveryStore
	Recipients outbound.EmailRecipientResolver
	Transport  outbound.MailTransport
	Clock      entity.Clock
	Timeout    time.Duration
}

// Result carries only safe evidence. Recovering includes a committed intent whose
// transport admission was denied, or a launch without a conclusive durable outcome.
// Durable refers to outcome evidence only, never permission for another launch.
// Addresses and templates are not returned.
type Result struct {
	Evidence   entity.OutcomeEvidence
	Durable    bool
	Recovering bool
}

// Send performs exactly one winning READY -> MAY_HAVE_STARTED transition. Repeating
// Send for the same fence must fail BeginLaunchCAS, even after lease expiry or restart.
func (c Controller) Send(ctx context.Context, decision entity.ReminderDecision, subject, body string) (Result, error) {
	if c.Store == nil || c.Recipients == nil || c.Transport == nil || c.Clock == nil || c.Timeout <= 0 || c.Timeout > 30*time.Second {
		return Result{}, domain.ErrUnapproved
	}
	if err := ValidateGranted(decision); err != nil {
		return Result{}, err
	}
	deadline := decision.Grant.NotAfter
	if d := c.Clock.Now().Add(c.Timeout); d.Before(deadline) {
		deadline = d
	}
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if !c.Clock.Now().Before(deadline) {
		return Result{}, domain.ErrDeadline
	}
	operation, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	if err := c.Store.StoreDecisionCAS(operation, decision.Binding.Fence, decision); err != nil {
		return Result{}, safe(err)
	}
	recipient, err := c.Recipients.ResolveCurrent(operation, decision.Binding.RecipientID)
	if err != nil {
		return Result{}, safe(err)
	}
	if !recipient.Eligible {
		return Result{}, domain.ErrForbidden
	}
	if !validMailbox(recipient.Address) {
		return Result{}, domain.ErrUnavailable
	}
	if operation.Err() != nil || !c.Clock.Now().Before(deadline) {
		return Result{}, domain.ErrDeadline
	}
	if err := c.Store.BeginLaunchCAS(operation, decision.Binding.Fence, c.Clock.Now()); err != nil {
		return Result{}, safe(err)
	}
	// The intent commit may itself consume the remaining deadline or observe
	// cancellation. Revalidate at the transport admission boundary; this is still
	// not physical-fence proof. Retain committed intent on non-admission so neither
	// this worker nor recovery can relabel it NOT_STARTED or launch a replacement.
	if operation.Err() != nil || ctx.Err() != nil || !c.Clock.Now().Before(deadline) {
		return Result{Recovering: true}, domain.ErrDeadline
	}
	// After this commit, cancellation and missing replies cannot establish NOT_STARTED.
	transport, transportErr := c.Transport.SendBounded(operation, decision.Binding.Fence, outbound.TransientMessage{To: recipient.Address, Subject: subject, Body: body})
	outcome := transport.Outcome
	if !outcome.ValidFor(entity.Email) || outcome == entity.NotStarted || (!transport.CleanupJoined && outcome != entity.RelayAccepted) {
		outcome = entity.Indeterminate
	}
	evidence := entity.OutcomeEvidence{ID: uuid.New(), Binding: decision.Binding, GrantID: decision.Grant.ID, Outcome: outcome, RecordedAt: c.Clock.Now()}
	result := Result{Evidence: evidence}
	// Use the bounded caller context. A cancelled/failed write leaves uncertainty for
	// primary recovery; no unbounded background write or automatic resend is attempted.
	if err := c.Store.RecordOutcomeCAS(operation, decision.Binding.Fence, evidence); err != nil {
		result.Recovering = true
		return result, safe(err)
	}
	result.Durable = true
	if transportErr != nil {
		return result, domain.ErrUnavailable
	}
	return result, nil
}

// Recover observes the same primary attempt. An absent outcome is unresolved, not
// authoritative no-effect evidence; the frozen port exposes no physical closure proof.
func (c Controller) Recover(ctx context.Context, decision entity.ReminderDecision) (Result, error) {
	if c.Store == nil {
		return Result{}, domain.ErrUnapproved
	}
	if err := ValidateGranted(decision); err != nil {
		return Result{}, err
	}
	state, err := c.Store.RecoverPrimary(ctx, decision.Binding.Fence)
	if err != nil {
		return Result{Recovering: true}, safe(err)
	}
	if !EqualDecision(state.Decision, decision) {
		return Result{Recovering: true}, domain.ErrConflict
	}
	if state.Outcome == nil {
		return Result{Recovering: true}, domain.ErrUnavailable
	}
	if err := ValidateEvidence(decision, *state.Outcome); err != nil {
		return Result{Recovering: true}, err
	}
	return Result{Evidence: *state.Outcome, Durable: true}, nil
}

// ScheduleRetry never sends and never reuses a grant. The store must atomically
// enforce attempt/deadline budgets and require a fresh Claim and authorization.
func (c Controller) ScheduleRetry(ctx context.Context, decision entity.ReminderDecision, next time.Time) error {
	if c.Store == nil || c.Recipients == nil || c.Clock == nil || c.Timeout <= 0 || c.Timeout > 30*time.Second {
		return domain.ErrUnapproved
	}
	now := c.Clock.Now()
	if !next.After(now) || !next.Before(decision.Binding.StartsAt) {
		return domain.ErrDeadline
	}
	// Recovery and recipient refresh share one bounded operation. The previous
	// grant may already be expired: it proves the outcome, not a new launch right.
	deadline := now.Add(min(c.Timeout, 5*time.Second))
	if next.Before(deadline) {
		deadline = next
	}
	operation, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	if operation.Err() != nil {
		return domain.ErrDeadline
	}
	recovered, err := c.Recover(operation, decision)
	if err != nil {
		return err
	}
	if operation.Err() != nil || !c.Clock.Now().Before(deadline) {
		return domain.ErrDeadline
	}
	if recovered.Evidence.Outcome != entity.TransientNotAccepted {
		return domain.ErrConflict
	}
	lookup, cancelLookup := context.WithTimeout(operation, 2*time.Second)
	defer cancelLookup()
	recipient, err := c.Recipients.ResolveCurrent(lookup, decision.Binding.RecipientID)
	if lookup.Err() != nil || !c.Clock.Now().Before(deadline) {
		return domain.ErrDeadline
	}
	if err != nil {
		return safe(err)
	}
	if !recipient.Eligible {
		return domain.ErrForbidden
	}
	if !validMailbox(recipient.Address) {
		return domain.ErrUnavailable
	}
	return safe(c.Store.ScheduleKnownSafeRetry(operation, decision.Binding.Fence, next))
}

func validMailbox(value string) bool {
	if value == "" || strings.ContainsAny(value, "\r\n") {
		return false
	}
	parsed, err := mail.ParseAddress(value)
	return err == nil && parsed.Name == "" && parsed.Address == value
}
func safe(err error) error {
	if err == nil {
		return nil
	}
	for _, allowed := range []error{domain.ErrStaleFence, domain.ErrConflict, domain.ErrDeadline, domain.ErrForbidden, domain.ErrNotFound, domain.ErrUnapproved} {
		if errors.Is(err, allowed) {
			return allowed
		}
	}
	return domain.ErrUnavailable
}

// ValidateGranted checks the authoritative immutable grant, not a shorter local
// execution timeout. The authoritative deadline is exactly min(L+30s, starts_at).
func ValidateGranted(d entity.ReminderDecision) error {
	if err := ValidateDecision(d); err != nil {
		return err
	}
	if d.Decision != entity.DecisionGranted {
		return domain.ErrConflict
	}
	return nil
}
func ValidateDecision(d entity.ReminderDecision) error {
	b := d.Binding
	if b.Channel != entity.Email || b.Kind != entity.ThirtyMinute || b.Fence.DeliveryID == uuid.Nil || b.Fence.AttemptID == uuid.Nil || b.Fence.OwnerID == uuid.Nil || b.Fence.Generation <= 0 || b.ReminderID == uuid.Nil || b.ContestID == uuid.Nil || b.RecipientID == uuid.Nil || b.ScheduleRevision <= 0 || b.StartsAt.IsZero() || b.PredecessorID == b.Fence.AttemptID || d.Revision <= 0 || d.ObservedAt.IsZero() {
		return domain.ErrConflict
	}
	switch d.Decision {
	case entity.DecisionGranted:
		if d.Category != entity.Eligible || d.Grant == nil || d.RetryAfter != nil {
			return domain.ErrConflict
		}
		g := d.Grant
		expected := g.AuthorizedAt.Add(30 * time.Second)
		if b.StartsAt.Before(expected) {
			expected = b.StartsAt
		}
		if g.ID == uuid.Nil || g.AuthorizedAt.IsZero() || g.AuthorizedAt.Before(b.StartsAt.Add(-30*time.Minute)) || !g.StartsAt.Equal(b.StartsAt) || !g.NotAfter.Equal(expected) || !g.AuthorizedAt.Before(g.NotAfter) {
			return domain.ErrConflict
		}
	case entity.DecisionDenied:
		if d.Grant != nil || d.RetryAfter != nil || (d.Category != entity.ObsoleteRevision && d.Category != entity.StartReached && d.Category != entity.RegistrationIneligible) {
			return domain.ErrConflict
		}
	case entity.DecisionClosed:
		if d.Grant != nil || d.RetryAfter != nil || d.Category != entity.Sealed {
			return domain.ErrConflict
		}
	case entity.DecisionDeferred:
		if d.Grant != nil || (d.Category != entity.ScheduleUnconfirmed && d.Category != entity.PredecessorUnresolved) || (d.RetryAfter != nil && !d.RetryAfter.After(d.ObservedAt)) {
			return domain.ErrConflict
		}
	default:
		return domain.ErrConflict
	}
	return nil
}
func ValidateEvidence(d entity.ReminderDecision, e entity.OutcomeEvidence) error {
	if ValidateGranted(d) != nil || e.ID == uuid.Nil || !EqualBinding(e.Binding, d.Binding) || e.GrantID != d.Grant.ID || !e.Outcome.ValidFor(entity.Email) || e.RecordedAt.IsZero() || !e.ContestCommittedAt.IsZero() || e.OutcomeRevision != 0 {
		return domain.ErrConflict
	}
	return nil
}
func EqualBinding(a, b entity.ReminderBinding) bool {
	return a.Fence == b.Fence && a.ReminderID == b.ReminderID && a.ContestID == b.ContestID && a.RecipientID == b.RecipientID && a.PredecessorID == b.PredecessorID && a.ScheduleRevision == b.ScheduleRevision && a.Channel == b.Channel && a.Kind == b.Kind && a.StartsAt.Equal(b.StartsAt)
}
func EqualDecision(a, b entity.ReminderDecision) bool {
	if !EqualBinding(a.Binding, b.Binding) || a.Decision != b.Decision || a.Revision != b.Revision || a.Category != b.Category || !a.ObservedAt.Equal(b.ObservedAt) || (a.Grant == nil) != (b.Grant == nil) || (a.RetryAfter == nil) != (b.RetryAfter == nil) {
		return false
	}
	if a.RetryAfter != nil && !a.RetryAfter.Equal(*b.RetryAfter) {
		return false
	}
	return a.Grant == nil || (a.Grant.ID == b.Grant.ID && a.Grant.AuthorizedAt.Equal(b.Grant.AuthorizedAt) && a.Grant.StartsAt.Equal(b.Grant.StartsAt) && a.Grant.NotAfter.Equal(b.Grant.NotAfter))
}
