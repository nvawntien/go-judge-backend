package domain

import "time"

const UnsupportedDisqualificationPolicy = "unsupported-disqualification-release-v1"
const DisqualificationNotImplemented = "not-implemented"
const DisqualificationAvailable = "available"

// A declaration is written only during NEW contest creation. It opts into the
// conditional release policy; it cannot replace the capability source at cutoff.
type DisqualificationDeclaration struct {
	Policy     string
	RecordedAt time.Time
}

type RatingDisqualificationEvidence struct {
	ID                  string
	Scope               RatingEligibilityRequest
	Complete            bool
	Capability          string
	Policy              string
	DeclaredAt          time.Time
	DisqualifiedUserIDs []string
}
