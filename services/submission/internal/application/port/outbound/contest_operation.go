package outbound

import (
	"context"
	"go-judge-system/services/submission/internal/application/dto"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
)

// ContestOperationRepository uses the owning primary. Lock and MarkCommitted
// require the existing TransactionManager context and must fail outside it.
type ContestOperationRepository interface {
	Get(context.Context, string) (*op.Operation, error)
	Prepare(context.Context, op.Request, string, string) (*op.Operation, error)
	Lock(context.Context, string) (*op.Operation, error)
	MarkCommitted(context.Context, op.Operation, op.Admission, op.Metadata) error
	// Abort locks the same durable operation as Commit. Absence is UNKNOWN.
	Abort(context.Context, op.Binding) (op.State, error)
	// ResolveBatch returns one coherent, primary snapshot in input order; at most 100.
	ResolveBatch(context.Context, []op.Binding) ([]op.Snapshot, error)
	ReconcileBatch(context.Context, string, []op.Binding) (op.Reconciliation, error)
}

// ContestAdmissionClient is an authenticated private Submission workload client.
// The application bounds each call to two seconds, with no database transaction.
// No transport or credentials are implemented by this candidate.
type ContestAdmissionClient interface {
	AdmitSubmission(context.Context, op.Binding) (op.Admission, error)
}

// ContestProblemReader resolves only reservation-authorized DSA metadata for a
// complete trusted Contest admission. It must not use practice visibility rules
// or treat caller-provided admission JSON as a bearer grant. The adapter must use
// authenticated Submission workload identity and Problem-owned reservation checks.
type ContestProblemReader interface {
	GetContestProblem(context.Context, op.Binding, op.Admission) (dto.ProblemMetadata, error)
}
