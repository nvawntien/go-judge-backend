package domain

import "time"

type Metadata struct {
	TabSwitchRule          bool   `json:",omitempty"`
	RatingReleaseID        string `json:",omitempty"`
	Title                  string
	CreatorID              string
	Draft                  Schedule
	CreatedAt              time.Time
	DisqualificationPolicy *DisqualificationDeclaration
}

type JudgedFact struct {
	Fingerprint string
	ID          string
	Binding     AdmissionBinding
	Submission  StandingSubmission
}

type ResultState struct {
	Revision            int64
	Finalized           bool
	Rows                []Standing
	SnapshotID          string
	FinalizationID      string
	SourceSnapshotIDs   []string
	RatingInputID       string
	RatingApplicationID string
	EligibilityChange   *EligibilityChange
	FactID              string
	PublicationID       string
	FinalizedAt         time.Time
	SnapshotCutoff      time.Time
}

type ReconciledOperation struct {
	Binding    AdmissionBinding
	Status     string
	Submission *StandingSubmission
	FenceID    string
}

type ReconciliationBatch struct {
	SnapshotID string
	Complete   bool
	// FinalizationID is a legacy candidate field, ignored by finalization.
	// Only the separate owning FinalizationSnapshot can authorize a freeze.
	FinalizationID string
	Operations     []ReconciledOperation
}

type FinalizationPublication struct {
	ContestID string
	State     ResultState
}

// FinalizationSnapshot is one durable Submission-owned observation of the entire
// closed manifest. Complete requires every operation resolved at the same cutoff.
// Ordinary ReconciliationBatch evidence cannot be promoted into this type.
type FinalizationSnapshot struct {
	RequestID  string
	ContestID  string
	SnapshotID string
	Cutoff     time.Time
	Complete   bool
	Operations []ReconciledOperation
}

// ResultCorrection retains evidence without mutating finalized standings/rating.
// RatingInputID identifies the immutable input until rating application exists.
type ResultCorrection struct {
	ID                  string
	Status              string
	Kind                string
	StandingsRevision   int64
	SnapshotID          string
	RatingInputID       string
	RatingApplicationID string
	EligibilityChange   *EligibilityChange
	Fact                *JudgedFact
	Observation         *ReconciledOperation
}
