package domain

import "time"

const InitialRating = 1500

// Eligibility is a complete owning snapshot, not unchecked public request input.
// Missing or uncertain participants prevent normal rating application.
type RatingEligibility struct {
	ID                string
	ContestID         string
	RatingInputID     string
	Complete          bool
	SnapshotID        string
	Cutoff            time.Time
	Participants      []RatingEligibilityEntry
	FlagsAvailable    bool
	Disqualifications *RatingDisqualificationEvidence
	Provenance        *RatingEligibilityProvenance `json:",omitempty"`
}

type RatingEligibilityEntry struct {
	UserID       string
	Known        bool
	Active       bool
	Suspended    bool
	Disqualified bool
	Flagged      bool
	Reason       string
}

type UserRating struct {
	UserID    string
	Rating    int
	Revision  int64
	UpdatedAt time.Time
}

type RatingChange struct {
	UserID       string
	Rank         int
	OldRating    int
	NewRating    int
	Delta        int
	UserRevision int64
}

type RatingApplication struct {
	ID                string
	ContestID         string
	RatingInputID     string
	StandingsRevision int64
	SnapshotID        string
	SnapshotCutoff    time.Time
	Algorithm         string
	CreatorID         string
	SchedulerIDs      []string
	Eligibility       RatingEligibility
	Changes           []RatingChange
	AppliedAt         time.Time
	FactID            string
	PublicationID     string
}

type RatingEligibilityRequest struct {
	ContestID     string
	RatingInputID string
	SnapshotID    string
	Cutoff        time.Time
	Participants  []string
}

// EligibilityChange is delivered only by an authenticated owning adapter. It is
// an observation for explicit correction work, never permission to rerate.
type EligibilityChange struct {
	ID               string
	UserID           string
	SourceSnapshotID string
	ObservedAt       time.Time
	Evidence         RatingEligibilityEntry
}
