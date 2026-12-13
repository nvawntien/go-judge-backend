package application

import (
	"context"
	"errors"
	"time"

	"go-judge-system/services/contest/internal/domain"
)

var (
	ErrForbidden   = errors.New("contest action forbidden")
	ErrNotFound    = errors.New("contest not found")
	ErrInvalid     = errors.New("invalid contest request")
	ErrConflict    = errors.New("contest evidence conflict")
	ErrUnavailable = errors.New("contest authority unavailable")
	// ErrEligibilityUncertain requires a positively observed unresolved owning
	// state. Missing rows and database failures have separate meanings.
	ErrEligibilityUncertain = errors.New("contest registration eligibility uncertain")
)

// Store serializes on a stable contest identity, including before its creation.
// It returns nil only after commit. Tx is valid only during the callback.
type Store interface {
	Transact(ctx context.Context, contestID string, fn func(Tx) error) error
}

// The contest anchor is held across all owned operations. Implementations that
// also lock child rows order them registration, reminder/channel, then attempt.
// Nil records with nil error represent authoritative absence on the primary.
type Tx interface {
	Now() (time.Time, error)
	Contest() (*domain.Contest, error)
	SaveContest(domain.Contest) error
	Schedule(revision int64) (*domain.Schedule, error)
	InsertSchedule(domain.Schedule) error
	// Registration may return ErrEligibilityUncertain for known unresolved owning evidence.
	Registration(userID string) (*domain.Registration, error)
	InsertRegistration(domain.Registration) error
	PublishRegistration(domain.RegistrationPublication) error
	Reminder(revision int64, userID string) (*domain.Reminder, error)
	Slot(reminderID string, channel domain.Channel) (*domain.Slot, error)
	SaveSlot(reminderID string, channel domain.Channel, slot domain.Slot) error
	Attempt(attemptID string) (*domain.Attempt, error)
	AppendDecision(domain.Binding, domain.Decision) error
	AppendOutcome(attemptID string, outcome domain.Outcome) error
}

type NewID func() (string, error)

func publicError(err error) error {
	if errors.Is(err, ErrForbidden) {
		return ErrForbidden
	}
	if errors.Is(err, ErrNotFound) {
		return ErrNotFound
	}
	return coreError(err)
}
