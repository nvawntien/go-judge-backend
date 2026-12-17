package outbound

import (
	"context"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// ReviewTransaction serializes all kinds on the author before content/review
// locks. Reserve addresses a real persisted cycle and never establishes
// eligibility, successful precheck or digest coverage.
type ReviewTransaction interface {
	Reserve(context.Context, reviewlifecycle.FrozenBinding) error
	// Claim preserves queue membership. The application must establish current
	// staff permission before entering the transaction; IDs grant no access.
	Claim(context.Context, reviewlifecycle.FrozenBinding) error
	// Supersede retires the exact current live cycle and releases its reservation.
	// The application must independently authorize this explicit command; neither
	// timeout nor uncertain execution is permission to supersede. Outcome.ID must
	// be the retired review ID. Immutable inputs and publication history remain.
	Supersede(context.Context, reviewlifecycle.FrozenBinding) error
	// Decide requires the exact current claim and a same-transaction moderation
	// publication before commit. Approval awaits complete public/dataset cutover.
	Decide(context.Context, reviewlifecycle.FrozenBinding, reviewlifecycle.Decision) (reviewlifecycle.DecisionReceipt, error)
}

// ReviewUnitOfWork journals one immutable logical command in the same transaction
// as its mutation and required publications. Work must not perform external RPC.
// Implementations resolve replay on the owning PRIMARY before invoking work.
// Work and its transaction operations are synchronous: do not retain the
// transaction or launch concurrent goroutines using it after the callback.
type ReviewUnitOfWork interface {
	Execute(context.Context, reviewlifecycle.Command, func(context.Context, ReviewTransaction) (reviewlifecycle.Outcome, error)) (reviewlifecycle.Outcome, error)
	Recover(context.Context, reviewlifecycle.Command) (reviewlifecycle.Outcome, error)
}
