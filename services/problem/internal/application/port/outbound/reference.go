package outbound

import (
	"context"

	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// ReferenceAuthority resolves an existing admitted reference dispatch. It must
// never enqueue a job, substitute a practice submission, or accept client results.
type ReferenceAuthority interface {
	ReadReferenceResult(context.Context, string) (reviewlifecycle.ReferenceResult, error)
}
