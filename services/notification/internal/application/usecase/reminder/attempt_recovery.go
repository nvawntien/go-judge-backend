// Package reminder contains dormant Notification-owned protocol logic. It does
// not allocate attempts, execute effects, or implement a native/network adapter.
package reminder

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// AttemptRecovery reconciles one already durably admitted attempt. The caller
// supplies owning-primary evidence and must persist the returned state under its
// current fence before using it. A returned grant is audit evidence, not an
// execution permit: clock health, deadline, ownership and channel gates remain.
// No in-memory cache substitutes for durable admission/history/CAS persistence.
type AttemptRecovery struct{ authority outbound.ReminderAuthority }

func NewAttemptRecovery(authority outbound.ReminderAuthority) *AttemptRecovery {
	return &AttemptRecovery{authority: authority}
}

// Authorize evaluates the SAME binding, observing it once on an uncertain reply.
// It never retries Authorize or allocates/replaces an attempt. Terminal evidence
// is returned unchanged, including expired grants, without renewed authorization.
func (r *AttemptRecovery) Authorize(ctx context.Context, b entity.ReminderBinding, durable entity.AttemptState) (entity.AttemptState, error) {
	return r.operation(ctx, b, durable, func(ctx context.Context) (entity.AttemptState, error) {
		if terminal(durable.Decision.Decision) {
			return clone(durable), nil
		}
		state, err := r.call(ctx, func(c context.Context) (entity.AttemptState, error) { return r.authority.Authorize(c, b) })
		if err != nil && recoverable(ctx, err) {
			state, err = r.call(ctx, func(c context.Context) (entity.AttemptState, error) { return r.authority.Resolve(c, b, false) })
		}
		if err != nil {
			return entity.AttemptState{}, safeError(err)
		}
		return reconcile(b, durable, state)
	})
}

// Resolve observes, or requests an authoritative seal for, the same binding.
// On an uncertain seal reply, it observes once without retrying the seal.
// A seal race may return GRANTED. UNKNOWN is never converted into no-grant proof.
func (r *AttemptRecovery) Resolve(ctx context.Context, b entity.ReminderBinding, durable entity.AttemptState, seal bool) (entity.AttemptState, error) {
	return r.operation(ctx, b, durable, func(ctx context.Context) (entity.AttemptState, error) {
		state, err := r.call(ctx, func(c context.Context) (entity.AttemptState, error) { return r.authority.Resolve(c, b, seal) })
		if seal && err != nil && recoverable(ctx, err) {
			state, err = r.call(ctx, func(c context.Context) (entity.AttemptState, error) { return r.authority.Resolve(c, b, false) })
		} else if seal && err == nil && !terminal(state.Decision.Decision) {
			// A successful seal returns a grant or terminal no-grant evidence.
			// Only an observation after an uncertain seal may be nonterminal.
			return entity.AttemptState{}, domain.ErrConflict
		}
		if err != nil {
			return entity.AttemptState{}, safeError(err)
		}
		return reconcile(b, durable, state)
	})
}

// Report requires already durable LOCAL outcome evidence. A lost report is
// observed through Resolve, never resent or interpreted as permission to execute.
// OutcomeRevision/ContestCommittedAt are zero before authoritative reporting;
// their later values are independent of the authorization decision revision.
func (r *AttemptRecovery) Report(ctx context.Context, b entity.ReminderBinding, durable entity.AttemptState, local entity.OutcomeEvidence) (entity.AttemptState, error) {
	return r.operation(ctx, b, durable, func(ctx context.Context) (entity.AttemptState, error) {
		if durable.Outcome == nil || !sameOutcome(*durable.Outcome, local) || validateOutcome(b, durable.Decision, local, false) != nil {
			return entity.AttemptState{}, domain.ErrConflict
		}
		state, err := r.call(ctx, func(c context.Context) (entity.AttemptState, error) { return r.authority.RecordOutcome(c, local) })
		if err != nil && recoverable(ctx, err) {
			state, err = r.call(ctx, func(c context.Context) (entity.AttemptState, error) { return r.authority.Resolve(c, b, false) })
		}
		if err != nil {
			return entity.AttemptState{}, safeError(err)
		}
		// Absence is uncertain even if a locally recorded outcome already exists.
		if validateState(b, state, true) != nil {
			return entity.AttemptState{}, domain.ErrConflict
		}
		if state.Outcome == nil {
			return entity.AttemptState{}, domain.ErrUnavailable
		}
		next, err := reconcile(b, durable, state)
		if err != nil {
			return entity.AttemptState{}, err
		}
		if !sameLocalOutcome(*next.Outcome, local) {
			return entity.AttemptState{}, domain.ErrConflict
		}
		return next, nil
	})
}

func (r *AttemptRecovery) operation(ctx context.Context, b entity.ReminderBinding, durable entity.AttemptState, work func(context.Context) (entity.AttemptState, error)) (entity.AttemptState, error) {
	if err := ctx.Err(); err != nil {
		return entity.AttemptState{}, err
	}
	if r == nil || r.authority == nil {
		return entity.AttemptState{}, domain.ErrUnavailable
	}
	if ValidateBinding(b) != nil || validateState(b, durable, false) != nil {
		return entity.AttemptState{}, domain.ErrConflict
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	result, err := work(ctx)
	if ctx.Err() != nil {
		return entity.AttemptState{}, ctx.Err()
	}
	if err != nil {
		return entity.AttemptState{}, err
	}
	return clone(result), nil
}
func (r *AttemptRecovery) call(ctx context.Context, work func(context.Context) (entity.AttemptState, error)) (entity.AttemptState, error) {
	if err := ctx.Err(); err != nil {
		return entity.AttemptState{}, err
	}
	call, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	state, err := work(call)
	if call.Err() != nil {
		return entity.AttemptState{}, call.Err()
	}
	return state, err
}
func recoverable(ctx context.Context, err error) bool {
	return ctx.Err() == nil && !errors.Is(err, domain.ErrConflict) && !errors.Is(err, domain.ErrForbidden) && !errors.Is(err, domain.ErrUnauthenticated) && !errors.Is(err, domain.ErrStaleFence) && !errors.Is(err, domain.ErrUnapproved)
}
func safeError(err error) error {
	for _, known := range []error{context.Canceled, context.DeadlineExceeded, domain.ErrConflict, domain.ErrForbidden, domain.ErrUnauthenticated, domain.ErrStaleFence, domain.ErrUnapproved} {
		if errors.Is(err, known) {
			return known
		}
	}
	return domain.ErrUnavailable // Never retain a private native/transport cause.
}

// ValidateBinding checks the immutable identity and captured start of an attempt.
func ValidateBinding(b entity.ReminderBinding) error {
	for _, id := range []uuid.UUID{b.Fence.DeliveryID, b.Fence.AttemptID, b.Fence.OwnerID, b.ReminderID, b.ContestID, b.RecipientID} {
		if id == uuid.Nil {
			return domain.ErrConflict
		}
	}
	if b.Fence.Generation <= 0 || b.ScheduleRevision <= 0 || (b.Channel != entity.Email && b.Channel != entity.InApp) || b.Kind != entity.ThirtyMinute || !timestamp(b.StartsAt) || b.PredecessorID == b.Fence.AttemptID {
		return domain.ErrConflict
	}
	return nil
}
func sameBinding(a, b entity.ReminderBinding) bool {
	return a.Fence == b.Fence && a.ReminderID == b.ReminderID && a.ContestID == b.ContestID && a.RecipientID == b.RecipientID && a.PredecessorID == b.PredecessorID && a.ScheduleRevision == b.ScheduleRevision && a.Channel == b.Channel && a.Kind == b.Kind && a.StartsAt.Equal(b.StartsAt)
}
func timestamp(t time.Time) bool {
	// Native Timestamp bounds apply to the UTC instant, not its presentation
	// zone. An otherwise valid local year can encode an out-of-range instant.
	year := t.UTC().Year()
	return !t.IsZero() && year >= 1 && year <= 9999
}
func terminal(c entity.DecisionClass) bool {
	return c == entity.DecisionGranted || c == entity.DecisionDenied || c == entity.DecisionClosed
}

// Category is part of the authoritative assessment, not an independent label.
// In particular uncertain categories cannot certify terminal no-grant evidence.
func validDecisionCategory(decision entity.DecisionClass, category entity.DecisionCategory) bool {
	switch decision {
	case entity.DecisionGranted:
		return category == entity.Eligible
	case entity.DecisionDenied:
		return category == entity.ObsoleteRevision || category == entity.StartReached || category == entity.RegistrationIneligible
	case entity.DecisionDeferred:
		return category.IsDeferred()
	case entity.DecisionClosed:
		return category == entity.Sealed
	case entity.DecisionUnknown:
		return category == entity.RecoveryUnknown
	}
	return false
}

// ValidateAuthorityState checks native authority evidence for the exact requested binding.
func ValidateAuthorityState(binding entity.ReminderBinding, state entity.AttemptState) error {
	if err := ValidateBinding(binding); err != nil {
		return err
	}
	return validateState(binding, state, true)
}

func validateState(b entity.ReminderBinding, s entity.AttemptState, remote bool) error {
	d := s.Decision
	if !sameBinding(b, d.Binding) || !validDecisionCategory(d.Decision, d.Category) {
		return domain.ErrConflict
	}
	switch d.Decision {
	case entity.DecisionUnknown:
		if d.Revision != 0 || !d.ObservedAt.IsZero() || d.Grant != nil || d.RetryAfter != nil || d.Category != entity.RecoveryUnknown || s.Outcome != nil {
			return domain.ErrConflict
		}
	case entity.DecisionGranted, entity.DecisionDenied, entity.DecisionDeferred, entity.DecisionClosed:
		if d.Revision <= 0 || !timestamp(d.ObservedAt) {
			return domain.ErrConflict
		}
	default:
		return domain.ErrConflict
	}
	if d.Decision == entity.DecisionGranted {
		g := d.Grant
		if g == nil || g.ID == uuid.Nil || !timestamp(g.AuthorizedAt) || !g.StartsAt.Equal(b.StartsAt) || !g.AuthorizedAt.Before(g.StartsAt) || g.AuthorizedAt.Before(g.StartsAt.Add(-30*time.Minute)) || d.Category != entity.Eligible {
			return domain.ErrConflict
		}
		end := g.AuthorizedAt.Add(30 * time.Second)
		if g.StartsAt.Before(end) {
			end = g.StartsAt
		}
		// A shorter caller/transport deadline limits local work; it must never
		// rewrite or legitimize a different authoritative grant deadline.
		if !timestamp(g.NotAfter) || !g.NotAfter.Equal(end) {
			return domain.ErrConflict
		}
	} else if d.Grant != nil {
		return domain.ErrConflict
	}
	if d.RetryAfter != nil && (d.Decision != entity.DecisionDeferred || !timestamp(*d.RetryAfter) || !d.RetryAfter.After(d.ObservedAt) || !d.RetryAfter.Before(b.StartsAt)) {
		return domain.ErrConflict
	}
	if s.Outcome != nil {
		return validateOutcome(b, d, *s.Outcome, remote)
	}
	return nil
}
func validateOutcome(b entity.ReminderBinding, d entity.ReminderDecision, o entity.OutcomeEvidence, remote bool) error {
	if !sameBinding(b, o.Binding) || d.Grant == nil || d.Decision != entity.DecisionGranted || o.GrantID != d.Grant.ID || o.ID == uuid.Nil || !o.Outcome.ValidFor(b.Channel) || !timestamp(o.RecordedAt) {
		return domain.ErrConflict
	}
	if o.OutcomeRevision < 0 || (o.OutcomeRevision == 0) != o.ContestCommittedAt.IsZero() {
		return domain.ErrConflict
	}
	if o.OutcomeRevision > 0 && !timestamp(o.ContestCommittedAt) {
		return domain.ErrConflict
	}
	if remote && o.OutcomeRevision == 0 {
		return domain.ErrConflict
	}
	return nil
}
func sameGrant(a, b *entity.Grant) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.ID == b.ID && a.AuthorizedAt.Equal(b.AuthorizedAt) && a.StartsAt.Equal(b.StartsAt) && a.NotAfter.Equal(b.NotAfter)
}
func sameDecision(a, b entity.ReminderDecision) bool {
	if a.Decision != b.Decision || a.Revision != b.Revision || a.Category != b.Category || !a.ObservedAt.Equal(b.ObservedAt) || !sameBinding(a.Binding, b.Binding) || !sameGrant(a.Grant, b.Grant) {
		return false
	}
	return (a.RetryAfter == nil && b.RetryAfter == nil) || (a.RetryAfter != nil && b.RetryAfter != nil && a.RetryAfter.Equal(*b.RetryAfter))
}
func sameLocalOutcome(a, b entity.OutcomeEvidence) bool {
	return sameBinding(a.Binding, b.Binding) && a.ID == b.ID && a.GrantID == b.GrantID && a.Outcome == b.Outcome && a.RecordedAt.Equal(b.RecordedAt)
}
func sameOutcome(a, b entity.OutcomeEvidence) bool {
	return sameLocalOutcome(a, b) && a.OutcomeRevision == b.OutcomeRevision && a.ContestCommittedAt.Equal(b.ContestCommittedAt)
}
func reconcile(b entity.ReminderBinding, known, incoming entity.AttemptState) (entity.AttemptState, error) {
	if ValidateAuthorityState(b, incoming) != nil {
		return entity.AttemptState{}, domain.ErrConflict
	}
	old, next := known.Decision, incoming.Decision
	if next.Decision == entity.DecisionUnknown {
		// UNKNOWN can never contradict/revoke known committed evidence or prove absence.
		if old.Decision != entity.DecisionUnknown {
			return entity.AttemptState{}, domain.ErrUnavailable
		}
		return clone(known), nil
	}
	if terminal(old.Decision) && (next.Revision >= old.Revision || terminal(next.Decision)) && !sameDecision(old, next) {
		return entity.AttemptState{}, domain.ErrConflict
	}
	if next.Revision == old.Revision && !sameDecision(old, next) {
		return entity.AttemptState{}, domain.ErrConflict
	}
	if next.Revision < old.Revision {
		if terminal(next.Decision) {
			return entity.AttemptState{}, domain.ErrConflict
		}
		incoming.Decision = old // Out-of-order deferral cannot regress an accepted assessment.
	}
	if known.Outcome != nil {
		if incoming.Outcome == nil {
			incoming.Outcome = known.Outcome
		} else {
			a, o := *known.Outcome, *incoming.Outcome
			if !sameLocalOutcome(a, o) || (a.OutcomeRevision > 0 && (a.OutcomeRevision != o.OutcomeRevision || !a.ContestCommittedAt.Equal(o.ContestCommittedAt))) {
				return entity.AttemptState{}, domain.ErrConflict
			}
		}
	}
	if validateState(b, incoming, false) != nil {
		return entity.AttemptState{}, domain.ErrConflict
	}
	return clone(incoming), nil
}
func clone(s entity.AttemptState) entity.AttemptState {
	if s.Decision.Grant != nil {
		v := *s.Decision.Grant
		s.Decision.Grant = &v
	}
	if s.Decision.RetryAfter != nil {
		v := *s.Decision.RetryAfter
		s.Decision.RetryAfter = &v
	}
	if s.Outcome != nil {
		v := *s.Outcome
		s.Outcome = &v
	}
	return s
}
