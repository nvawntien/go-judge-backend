package contest

import (
	"context"
	"time"

	"go-judge-system/services/submission/internal/application/port/outbound"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
)

type FinalizationSnapshots struct {
	repository outbound.ContestFinalizationRepository
}

func NewFinalizationSnapshots(repository outbound.ContestFinalizationRepository) *FinalizationSnapshots {
	return &FinalizationSnapshots{repository: repository}
}

// FinalizationSnapshot is private application source. An inbound adapter must
// authorize the verified Contest workload/exact method before calling it.
func (s *FinalizationSnapshots) FinalizationSnapshot(ctx context.Context, requestID, contestID string, admissions []op.Admission) (op.FinalizationSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return op.FinalizationSnapshot{}, err
	}
	r, err := op.NewFinalizationRequest(requestID, contestID, admissions)
	if err != nil {
		return op.FinalizationSnapshot{}, err
	}
	if s == nil || s.repository == nil {
		return op.FinalizationSnapshot{}, op.ErrUnavailable
	}
	// Keep the validation baseline separate from the adapter's mutable slice.
	adapterRequest, err := op.NewFinalizationRequest(r.RequestID, r.ContestID, r.Admissions)
	if err != nil {
		return op.FinalizationSnapshot{}, err
	}
	result, err := s.repository.FinalizationSnapshot(ctx, adapterRequest)
	if err = safe(ctx, err); err != nil {
		return op.FinalizationSnapshot{}, err
	}
	if result.Validate(r) != nil {
		return op.FinalizationSnapshot{}, op.ErrUnavailable
	}
	if err := safe(ctx, nil); err != nil {
		return op.FinalizationSnapshot{}, err
	}
	return result, nil
}
