package domain

import (
	"go-judge-system/pkg/contestwindow"
	"time"
)

// ContestDuration is the fixed product window for this release. Transports must
// use the owning schedule constructor rather than select their own duration.
const ContestDuration = contestwindow.Duration

func NewSchedule(startsAt time.Time, problemIDs []int64) Schedule {
	return Schedule{StartsAt: startsAt.UTC(), EndsAt: startsAt.Add(ContestDuration).UTC(), ProblemIDs: append([]int64(nil), problemIDs...)}
}

type Schedule struct {
	Revision   int64
	StartsAt   time.Time
	EndsAt     time.Time
	ProblemIDs []int64
}

type Intent struct {
	OperationID string
	SchedulerID string
	Schedule    Schedule
}

type ReservationEvidence struct {
	OperationID         string
	ContestID           string
	Revision            int64
	StartsAt            time.Time
	EndsAt              time.Time
	ConfirmedProblemIDs []int64
}

type Contest struct {
	ID                        string
	CurrentRevision           int64
	Pending                   *Intent
	LastConfirmedOperationID  string
	AdmissionClosedAt         time.Time
	FinalizationRequestID     string
	SchedulerIDs              []string
	SchedulerEvidenceComplete bool
}

type Registration struct {
	ID     string
	UserID string
}

type Reminder struct {
	ID        string
	FactID    string
	ContestID string
	Revision  int64
	UserID    string
}

type RegistrationPublication struct {
	ContestID    string
	Registration Registration
	OccurredAt   time.Time
}
