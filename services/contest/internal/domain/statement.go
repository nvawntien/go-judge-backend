package domain

import "time"

const RegisteredStatementPolicy = "registered-from-start"

type StatementBinding struct {
	ContestID string
	UserID    string
	ProblemID int64
}

// StatementAccess is a current owning observation, not a reusable admission,
// practice or testcase grant. Problem reauthorizes every read using its current
// account/content restrictions; native transport must bind the verified actor.
type StatementAccess struct {
	Binding          StatementBinding
	ScheduleRevision int64
	RegistrationID   string
	ObservedAt       time.Time
	StartsAt         time.Time
	ContestEndsAt    time.Time
	Policy           string
	// Nil means the approved statement policy has no automatic post-end expiry.
	// ContestEndsAt still bounds NEW submissions, never this read-only permission.
	AccessExpiresAt *time.Time
}
