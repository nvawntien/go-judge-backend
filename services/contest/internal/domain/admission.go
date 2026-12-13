package domain

import "time"

// AdmissionBinding is allocated and validated by Submission before calling the
// authenticated private Contest boundary. None of its identity fields may change
// on a retry of the same logical operation.
type AdmissionBinding struct {
	OperationID  string
	ContestID    string
	UserID       string
	ProblemID    int64
	SubmissionID int64
}

type Admission struct {
	Binding          AdmissionBinding
	RegistrationID   string
	ScheduleRevision int64
	AdmittedAt       time.Time
}
