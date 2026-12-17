package outbound

import (
	"context"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
)

// ContestFinalizationRepository owns the primary durable whole-manifest snapshot.
// It must reject enclosing transactions and return only committed evidence.
type ContestFinalizationRepository interface {
	FinalizationSnapshot(context.Context, op.FinalizationRequest) (op.FinalizationSnapshot, error)
}
