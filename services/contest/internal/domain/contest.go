package domain

import "time"

type Schedule struct {
	Revision   int64
	StartsAt   time.Time
	EndsAt     time.Time
	ProblemIDs []int64
}

type Intent struct {
	OperationID string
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
	ID                       string
	CurrentRevision          int64
	Pending                  *Intent
	LastConfirmedOperationID string
	AdmissionClosedAt        time.Time
	FinalizationRequestID    string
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
