package contestreservation

import (
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/problem/internal/domain"
	"time"
)

// Admission is the complete Contest-issued admission binding. OperationID is
// the submission admission operation, NOT the Problem scheduling operation.
// ScheduleRevision and AdmittedAt must come from verified Contest evidence.
type Admission struct {
	OperationID      string
	ContestID        string
	UserID           string
	RegistrationID   string
	SubmissionID     int64
	ProblemID        int64
	ScheduleRevision int64
	AdmittedAt       time.Time
}

func (a Admission) Validate() error {
	if !ValidUUID(a.OperationID) || !ValidUUID(a.ContestID) || !ValidUUID(a.UserID) || !ValidUUID(a.RegistrationID) || a.SubmissionID <= 0 || a.ProblemID <= 0 || a.ScheduleRevision <= 0 || a.AdmittedAt.IsZero() || a.AdmittedAt.UTC().Year() < 1 || a.AdmittedAt.UTC().Year() > 9999 {
		return domain.ErrInvalidInput
	}
	return nil
}

// SubmissionMetadata intentionally has no statement, examples, testcase access,
// source, author identity or visibility override. Limits use existing units.
type SubmissionMetadata struct {
	ID          int64
	Title       string
	Slug        string
	Track       contenttrack.Track
	TimeLimit   float64 // seconds, matching existing GetProblem
	MemoryLimit int64   // MiB, matching existing GetProblem
}
