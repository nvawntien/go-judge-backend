package outbound

import (
	"context"
	"time"
)

const ReviewAdmissionPurpose = "review-admission-v1"

// ReviewAuthorityRequest mirrors Submission's accepted owning Request (PR139).
// Private adapters must authenticate the Problem workload before owner reads.
// Caller headers/roles and these IDs alone supply no eligibility authority.
type ReviewAuthorityRequest struct {
	RequestID, AuthorID, ReviewID, RevisionID string
	Purpose                                   string
}

type ReviewAccountObservation struct {
	Request    ReviewAuthorityRequest
	Eligible   bool
	ObservedAt time.Time
}

type ReviewSolveObservation struct {
	Request          ReviewAuthorityRequest
	DistinctAccepted int64
	ObservedAt       time.Time
}

// A negative observation is an authoritative denial, never an availability error.
// Dependency/authentication/time failures return an error, never a negative grant.
type ReviewAccountAuthority interface {
	ObserveAccount(context.Context, ReviewAuthorityRequest) (ReviewAccountObservation, error)
}

// No boolean threshold, fabricated expiry or local status reinterpretation:
// adapters map accepted Submission139's current own-primary count and time.
type ReviewSolveAuthority interface {
	ObserveSolves(context.Context, ReviewAuthorityRequest) (ReviewSolveObservation, error)
}
