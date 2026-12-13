package application

import (
	"context"
	"errors"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"go-judge-system/services/contest/internal/domain"
)

const (
	reminderLead        = 30 * time.Minute
	maxReminderGrant    = 30 * time.Second
	maxWorkerFenceBytes = 256
	maxPredecessorDepth = 64
)

var ErrReminderCaller = errors.New("contest reminder authority forbidden")

// ReminderCaller is supplied by a trusted entry point after workload
// authentication and method authorization. It is never a request field.
type ReminderCaller uint8

const NotificationReminderCaller ReminderCaller = 1

type ReminderAuthority struct {
	store Store
	newID NewID
}

func NewReminderAuthority(store Store, newID NewID) *ReminderAuthority {
	return &ReminderAuthority{store: store, newID: newID}
}

func (a *ReminderAuthority) AuthorizeReminderAttempt(ctx context.Context, caller ReminderCaller, b domain.Binding) (domain.Attempt, error) {
	return a.transact(ctx, caller, b, func(tx Tx, b domain.Binding, current *domain.Attempt) (domain.Attempt, error) {
		if current != nil && current.Decision.Class != domain.DeferredNoGrant {
			return *current, nil
		}
		c, confirmed, err := scheduleForBinding(tx, b)
		if err != nil {
			return domain.Attempt{}, err
		}

		now, err := authorityNow(tx)
		if err != nil {
			return domain.Attempt{}, err
		}
		decision := domain.Decision{Class: domain.DeniedIneligible, ObservedAt: now}
		switch {
		case confirmed && c.CurrentRevision != b.Revision:
			decision.Reason = domain.ObsoleteRevision
		case !now.Before(b.StartsAt):
			decision.Reason = domain.ContestStarted
		case !confirmed || c.Pending != nil:
			decision.Class = domain.DeferredNoGrant
			decision.Reason = domain.ScheduleUnconfirmed
		default:
			decision, err = a.assessCurrent(ctx, tx, b, now)
			if err != nil {
				return domain.Attempt{}, err
			}
		}
		if decision.Class == domain.DeferredNoGrant {
			decision.RetryAfter = min(time.Second, b.StartsAt.Sub(decision.ObservedAt)/2)
		}
		attempt, err := appendAssessment(tx, b, current, decision)
		if err != nil {
			return domain.Attempt{}, err
		}
		if decision.Class == domain.Granted {
			slot := domain.Slot{DeliveryID: b.DeliveryID, LastGrantedAttemptID: b.AttemptID}
			if err := tx.SaveSlot(b.ReminderID, b.Channel, slot); err != nil {
				return domain.Attempt{}, ErrUnavailable
			}
		}
		return attempt, nil
	})
}

// A matching pending intent identifies a possible revision without providing
// authority to grant. Its immutable start must match again after confirmation.
func scheduleForBinding(tx Tx, b domain.Binding) (*domain.Contest, bool, error) {
	contest, err := tx.Contest()
	if err != nil {
		return nil, false, ErrUnavailable
	}
	if contest == nil {
		return nil, false, ErrConflict
	}
	schedule, err := tx.Schedule(b.Revision)
	if err != nil {
		return nil, false, ErrUnavailable
	}
	confirmed := schedule != nil
	if !confirmed && contest.Pending != nil {
		schedule = &contest.Pending.Schedule
	}
	if schedule == nil || schedule.Revision != b.Revision || !schedule.StartsAt.Equal(b.StartsAt) {
		return nil, false, ErrConflict
	}
	return contest, confirmed, nil
}

func (a *ReminderAuthority) assessCurrent(ctx context.Context, tx Tx, b domain.Binding, now time.Time) (domain.Decision, error) {
	decision := domain.Decision{Class: domain.DeferredNoGrant, ObservedAt: now}
	registration, err := tx.Registration(b.UserID)
	eligibilityUncertain := errors.Is(err, ErrEligibilityUncertain)
	if err != nil && !eligibilityUncertain {
		return domain.Decision{}, ErrUnavailable
	}
	reminder, err := tx.Reminder(b.Revision, b.UserID)
	if err != nil {
		return domain.Decision{}, ErrUnavailable
	}
	if reminder == nil || reminder.ID != b.ReminderID || reminder.ContestID != b.ContestID ||
		reminder.Revision != b.Revision || reminder.UserID != b.UserID {
		return domain.Decision{}, ErrConflict
	}
	if eligibilityUncertain {
		decision.Reason = domain.EligibilityUncertain
		return decision, nil
	}
	if registration == nil {
		decision.Class = domain.DeniedIneligible
		decision.Reason = domain.RegistrationIneligible
		return decision, nil
	}
	if registration.UserID != b.UserID || registration.ID == "" {
		return domain.Decision{}, ErrUnavailable
	}
	if now.Before(b.StartsAt.Add(-reminderLead)) {
		decision.Reason = domain.TriggerPending
		return decision, nil
	}
	slot, err := tx.Slot(b.ReminderID, b.Channel)
	if err != nil {
		return domain.Decision{}, ErrUnavailable
	}
	decision.Reason, err = assessPredecessor(ctx, tx, b, slot)
	if err != nil || decision.Reason != "" {
		return decision, err
	}
	// A database lock or store call may have consumed the remaining window.
	// Use the owning clock again immediately before writing new grant evidence.
	if a.newID == nil {
		return domain.Decision{}, ErrUnavailable
	}
	id, err := a.newID()
	if err != nil || !domain.IsCanonicalUUID(id) {
		return domain.Decision{}, ErrUnavailable
	}
	now, err = authorityNow(tx)
	if err != nil {
		return domain.Decision{}, err
	}
	decision.ObservedAt = now
	if !now.Before(b.StartsAt) {
		decision.Class = domain.DeniedIneligible
		decision.Reason = domain.ContestStarted
		return decision, nil
	}
	if now.Before(b.StartsAt.Add(-reminderLead)) {
		decision.Reason = domain.TriggerPending
		return decision, nil
	}
	deadline := now.Add(maxReminderGrant)
	if b.StartsAt.Before(deadline) {
		deadline = b.StartsAt
	}
	decision.Class = domain.Granted
	decision.Grant = &domain.Grant{ID: id, AuthorizedAt: now, NotAfter: deadline}
	return decision, nil
}

func assessPredecessor(ctx context.Context, tx Tx, b domain.Binding, slot *domain.Slot) (domain.Reason, error) {
	if slot != nil && slot.DeliveryID != b.DeliveryID {
		return "", ErrConflict
	}
	if ctx.Err() != nil {
		return "", ErrUnavailable
	}
	// A chain may contain several proposed attempts that never received
	// grants. Bound work under the Contest lock and validate each link until
	// reaching a prior grant or the root of a no-grant history.
	seen := map[string]bool{b.AttemptID: true}
	id := b.PredecessorAttemptID
	for depth := 0; id != ""; depth++ {
		if seen[id] || !domain.IsCanonicalUUID(id) {
			return "", ErrConflict
		}
		if depth >= maxPredecessorDepth || ctx.Err() != nil {
			return "", ErrUnavailable
		}
		seen[id] = true
		predecessor, err := tx.Attempt(id)
		if ctx.Err() != nil {
			return "", ErrUnavailable
		}
		if errors.Is(err, ErrConflict) {
			return "", ErrConflict
		}
		if err != nil {
			return "", ErrUnavailable
		}
		if predecessor == nil {
			return domain.PredecessorUnresolved, nil
		}
		p := predecessor.Binding
		if p.AttemptID != id || p.ContestID != b.ContestID || p.Revision != b.Revision ||
			!p.StartsAt.Equal(b.StartsAt) || p.UserID != b.UserID || p.ReminderID != b.ReminderID ||
			p.Channel != b.Channel || p.DeliveryID != b.DeliveryID {
			return "", ErrConflict
		}
		switch predecessor.Decision.Class {
		case domain.DeniedIneligible, domain.ClosedNoGrant:
			// A seal clears that proposed attempt only. Earlier attempts
			// still need their own authoritative terminal evidence.
			id = p.PredecessorAttemptID
		case domain.DeferredNoGrant:
			return domain.PredecessorUnresolved, nil
		case domain.Granted:
			return assessGrantedPredecessor(b.Channel, slot, predecessor)
		default:
			return "", ErrUnavailable
		}
	}
	if slot != nil {
		return domain.RetryBlocked, nil
	}
	return "", nil
}

func assessGrantedPredecessor(channel domain.Channel, slot *domain.Slot, predecessor *domain.Attempt) (domain.Reason, error) {
	if slot == nil || slot.LastGrantedAttemptID != predecessor.Binding.AttemptID {
		return "", ErrConflict
	}
	if predecessor.Outcome == nil {
		return domain.PredecessorUnresolved, nil
	}
	report := predecessor.Outcome.Report
	if predecessor.Decision.Grant == nil || report.AuthorizationID != predecessor.Decision.Grant.ID ||
		!validOutcomeFor(channel, report.Kind) {
		return "", ErrUnavailable
	}
	if report.Kind == domain.NotStarted ||
		(channel == domain.Email && report.Kind == domain.TransientNotAccepted) ||
		(channel == domain.InApp && report.Kind == domain.EffectNotCommitted) {
		return "", nil
	}
	return domain.RetryBlocked, nil
}

func (a *ReminderAuthority) ResolveReminderAttempt(ctx context.Context, caller ReminderCaller, b domain.Binding, mode domain.ResolveMode) (domain.Attempt, error) {
	return a.transact(ctx, caller, b, func(tx Tx, b domain.Binding, current *domain.Attempt) (domain.Attempt, error) {
		switch mode {
		case domain.Observe:
			if current != nil {
				return *current, nil
			}
			return domain.Attempt{Binding: b, Decision: domain.Decision{Class: domain.Unknown}}, nil
		case domain.SealNoGrant:
			if current != nil && current.Decision.Class != domain.DeferredNoGrant {
				return *current, nil
			}
			if current == nil {
				if _, _, err := scheduleForBinding(tx, b); err != nil {
					return domain.Attempt{}, err
				}
			}
			now, err := authorityNow(tx)
			if err != nil {
				return domain.Attempt{}, err
			}
			return appendAssessment(tx, b, current, domain.Decision{
				Class: domain.ClosedNoGrant, Reason: domain.ExplicitSeal, ObservedAt: now,
			})
		default:
			return domain.Attempt{}, ErrInvalid
		}
	})
}

func (a *ReminderAuthority) RecordReminderAttemptOutcome(ctx context.Context, caller ReminderCaller, b domain.Binding, report domain.OutcomeReport) (domain.Attempt, error) {
	return a.transact(ctx, caller, b, func(tx Tx, b domain.Binding, current *domain.Attempt) (domain.Attempt, error) {
		if !domain.IsCanonicalUUID(report.AuthorizationID) || !domain.IsCanonicalUUID(report.EvidenceID) ||
			!validAuthorityTime(report.RecordedAt) || !validOutcomeFor(b.Channel, report.Kind) {
			return domain.Attempt{}, ErrInvalid
		}
		if current == nil || current.Decision.Class != domain.Granted || current.Decision.Grant == nil ||
			current.Decision.Grant.ID != report.AuthorizationID {
			return domain.Attempt{}, ErrConflict
		}
		if current.Outcome != nil {
			saved := current.Outcome.Report
			if saved.AuthorizationID != report.AuthorizationID || saved.Kind != report.Kind ||
				saved.EvidenceID != report.EvidenceID || !saved.RecordedAt.Equal(report.RecordedAt) {
				return domain.Attempt{}, ErrConflict
			}
			return *current, nil
		}
		now, err := authorityNow(tx)
		if err != nil {
			return domain.Attempt{}, err
		}
		report.RecordedAt = report.RecordedAt.UTC()
		outcome := domain.Outcome{Report: report, Revision: 1, CommittedAt: now}
		if err := tx.AppendOutcome(b.AttemptID, outcome); err != nil {
			return domain.Attempt{}, ErrUnavailable
		}
		attempt := *current
		attempt.Outcome = &outcome
		return attempt, nil
	})
}

func (a *ReminderAuthority) transact(ctx context.Context, caller ReminderCaller, b domain.Binding, fn func(Tx, domain.Binding, *domain.Attempt) (domain.Attempt, error)) (domain.Attempt, error) {
	if caller != NotificationReminderCaller {
		return domain.Attempt{}, ErrReminderCaller
	}
	if !validAuthorityBinding(b) {
		return domain.Attempt{}, ErrInvalid
	}
	b.StartsAt = b.StartsAt.UTC()
	var state domain.Attempt
	err := a.store.Transact(ctx, b.ContestID, func(tx Tx) error {
		current, err := tx.Attempt(b.AttemptID)
		if errors.Is(err, ErrConflict) {
			return ErrConflict
		}
		if err != nil {
			return ErrUnavailable
		}
		if current != nil && !sameAuthorityBinding(current.Binding, b) {
			return ErrConflict
		}
		state, err = fn(tx, b, current)
		return err
	})
	switch err {
	case nil:
		return state, nil
	case ErrConflict, ErrInvalid:
		return domain.Attempt{}, err
	default:
		return domain.Attempt{}, ErrUnavailable
	}
}

func appendAssessment(tx Tx, b domain.Binding, current *domain.Attempt, decision domain.Decision) (domain.Attempt, error) {
	decision.Revision = 1
	if current != nil {
		if current.Decision.Revision <= 0 || current.Decision.Revision == math.MaxInt64 {
			return domain.Attempt{}, ErrUnavailable
		}
		decision.Revision = current.Decision.Revision + 1
	}
	if err := tx.AppendDecision(b, decision); err != nil {
		if errors.Is(err, ErrConflict) {
			return domain.Attempt{}, ErrConflict
		}
		return domain.Attempt{}, ErrUnavailable
	}
	return domain.Attempt{Binding: b, Decision: decision}, nil
}

func authorityNow(tx Tx) (time.Time, error) {
	now, err := tx.Now()
	if err != nil || !validAuthorityTime(now) {
		return time.Time{}, ErrUnavailable
	}
	return now.UTC(), nil
}

func validAuthorityBinding(b domain.Binding) bool {
	return domain.IsCanonicalUUID(b.ContestID) && b.Revision > 0 && validAuthorityTime(b.StartsAt) &&
		domain.IsCanonicalUUID(b.UserID) && domain.IsCanonicalUUID(b.ReminderID) && domain.IsCanonicalUUID(b.DeliveryID) &&
		domain.IsCanonicalUUID(b.AttemptID) && (b.Channel == domain.Email || b.Channel == domain.InApp) &&
		len(b.WorkerFence) > 0 && len(b.WorkerFence) <= maxWorkerFenceBytes && utf8.ValidString(b.WorkerFence) &&
		!strings.ContainsRune(b.WorkerFence, 0) && (b.PredecessorAttemptID == "" ||
		(domain.IsCanonicalUUID(b.PredecessorAttemptID) && b.PredecessorAttemptID != b.AttemptID))
}

func sameAuthorityBinding(a, b domain.Binding) bool {
	return a.ContestID == b.ContestID && a.Revision == b.Revision && a.StartsAt.Equal(b.StartsAt) &&
		a.UserID == b.UserID && a.ReminderID == b.ReminderID && a.DeliveryID == b.DeliveryID &&
		a.Channel == b.Channel && a.AttemptID == b.AttemptID && a.WorkerFence == b.WorkerFence &&
		a.PredecessorAttemptID == b.PredecessorAttemptID
}

func validAuthorityTime(t time.Time) bool {
	return !t.IsZero() && t.UTC().Year() >= 1 && t.UTC().Year() <= 9999
}

func validOutcomeFor(channel domain.Channel, outcome domain.OutcomeKind) bool {
	switch channel {
	case domain.Email:
		switch outcome {
		case domain.NotStarted, domain.TransientNotAccepted, domain.PermanentNotAccepted, domain.RelayAccepted, domain.Indeterminate:
			return true
		}
	case domain.InApp:
		switch outcome {
		case domain.NotStarted, domain.EffectCommitted, domain.EffectNotCommitted:
			return true
		}
	}
	return false
}
