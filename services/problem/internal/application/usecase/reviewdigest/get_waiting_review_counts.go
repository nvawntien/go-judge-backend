package reviewdigest

import (
	"context"
	"errors"

	"go-judge-system/services/problem/internal/application/port/outbound"
	domain "go-judge-system/services/problem/internal/domain/reviewdigest"
)

type Service struct {
	repository outbound.ReviewDigestRepository
	clock      domain.Clock
}

func New(repository outbound.ReviewDigestRepository, clock domain.Clock) *Service {
	return &Service{repository: repository, clock: clock}
}

// Execute returns only validated immutable evidence. The private adapter must
// derive caller from verified transport authentication before invoking it.
// Retry budgets belong to Notification; this use case never retries storage.
func (s *Service) Execute(ctx context.Context, requestID string, due domain.Instant, caller string) (domain.Snapshot, error) {
	if err := ctx.Err(); err != nil {
		return domain.Snapshot{}, err
	}
	binding := domain.Binding{RequestID: requestID, Caller: caller, Purpose: domain.CountsPurpose, Due: due}
	if err := binding.Validate(); err != nil {
		return domain.Snapshot{}, err
	}
	if s == nil || s.repository == nil || s.clock == nil {
		return domain.Snapshot{}, domain.ErrUnavailable
	}
	if _, err := domain.Window(s.clock.Now(), due); err != nil {
		return domain.Snapshot{}, err
	}
	evidence, err := s.repository.GetOrCreate(ctx, binding)
	if contextErr := ctx.Err(); contextErr != nil {
		return domain.Snapshot{}, contextErr
	}
	if err != nil {
		return domain.Snapshot{}, sanitized(err)
	}
	if err := evidence.Validate(binding); err != nil {
		return domain.Snapshot{}, err
	}
	now := s.clock.Now()
	if _, err := domain.Window(now, due); err != nil {
		return domain.Snapshot{}, err
	}
	// A database observation from the application's future signals clock
	// disagreement. Past observations are allowed for immutable same-ID replay.
	if evidence.ObservedAt.Compare(domain.NewInstant(now)) > 0 {
		return domain.Snapshot{}, domain.ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return domain.Snapshot{}, err
	}
	return evidence, nil
}

func sanitized(err error) error {
	for _, allowed := range []error{domain.ErrInvalidArgument, domain.ErrFailedPrecondition, domain.ErrOutOfRange, domain.ErrUnavailable, context.Canceled, context.DeadlineExceeded} {
		if errors.Is(err, allowed) {
			return allowed
		}
	}
	return domain.ErrUnavailable
}
