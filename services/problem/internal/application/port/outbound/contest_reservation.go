package outbound

import (
	"context"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
)

// ContestReservationRepository is Problem-owned. Callers must pass the trusted
// scheduling authorization check before invoking it. It exposes no content.
type ContestReservationRepository interface {
	Apply(context.Context, reservation.Command) (reservation.Evidence, error)
	// Resolve returns nil for UNKNOWN, not terminal absence or permission to release.
	Resolve(context.Context, reservation.Command) (*reservation.Evidence, error)
}

// ContestAdmissionAuthority must authenticate/authorize the Submission workload
// and verify the COMPLETE admission against trusted Contest-issued evidence.
// Implementations belong to the existing trusted service/application boundary;
// a caller-provided label, role, timestamp or boolean is insufficient.
// No implementation is installed by this transport-independent increment.
type ContestAdmissionAuthority interface {
	AuthorizeAdmission(context.Context, reservation.Admission) error
}

type ContestSubmissionMetadataRepository interface {
	GetSubmissionMetadata(context.Context, reservation.Admission) (reservation.SubmissionMetadata, error)
}
