package email

import (
	"context"
	"errors"
	"math/rand/v2"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

const (
	workerPollInterval = 2 * time.Second
	workerReadTimeout  = 2 * time.Second
	workerWorkTimeout  = 15 * time.Second
	workerBatchSize    = 4
)

// WorkQueue supplies bounded owning-primary hints. The attempt operations,
// rather than the hints, enforce the durable fence and launch CAS.
type WorkQueue interface {
	DueEmailIDs(context.Context, int) ([]uuid.UUID, error)
	RecoverableEmailFences(context.Context, int) ([]entity.Fence, error)
}

type AttemptProcessor interface {
	ClaimAndProcess(context.Context, uuid.UUID) (entity.Fence, entity.AttemptState, error)
	Process(context.Context, entity.Fence) (entity.AttemptState, error)
	ScheduleRetry(context.Context, entity.ReminderDecision, time.Time) error
}

// RunWorker polls both durable recovery and new work immediately on startup,
// then waits between passes. All operations are synchronous, so callers can
// cancel and join RunWorker before closing the transport or its private clients.
// report receives only a controlled error category and must return promptly.
func RunWorker(ctx context.Context, queue WorkQueue, attempts AttemptProcessor, clock entity.Clock, report func(error)) error {
	return runWorker(ctx, queue, attempts, clock, workerPollInterval, report)
}

func runWorker(ctx context.Context, queue WorkQueue, attempts AttemptProcessor, clock entity.Clock, interval time.Duration, report func(error)) error {
	if queue == nil || attempts == nil || clock == nil {
		return domain.ErrUnapproved
	}
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
			if ctx.Err() != nil {
				return ctx.Err()
			}
			runPass(ctx, queue, attempts, clock, report)
			timer.Reset(interval)
		}
	}
}

func runPass(ctx context.Context, queue WorkQueue, attempts AttemptProcessor, clock entity.Clock, report func(error)) {
	reportFailure := func(err error) {
		if report == nil || ctx.Err() != nil || err == nil ||
			errors.Is(err, domain.ErrStaleFence) || errors.Is(err, domain.ErrNotFound) ||
			errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrDeadline) ||
			errors.Is(err, domain.ErrForbidden) {
			return
		}
		report(domain.ErrUnavailable)
	}

	read, cancel := context.WithTimeout(ctx, workerReadTimeout)
	fences, err := queue.RecoverableEmailFences(read, workerBatchSize)
	if err == nil {
		err = read.Err()
	}
	cancel()
	reportFailure(err)
	seen := make(map[uuid.UUID]struct{}, workerBatchSize*2)
	if err == nil {
		for _, fence := range fences[:min(len(fences), workerBatchSize)] {
			if ctx.Err() != nil {
				return
			}
			if _, duplicate := seen[fence.DeliveryID]; duplicate {
				continue
			}
			seen[fence.DeliveryID] = struct{}{}
			work, cancel := context.WithTimeout(ctx, workerWorkTimeout)
			state, err := attempts.Process(work, fence)
			if err == nil {
				err = retryAcknowledged(work, attempts, clock, fence, state)
			}
			cancel()
			reportFailure(err)
		}
	}
	if ctx.Err() != nil {
		return
	}
	read, cancel = context.WithTimeout(ctx, workerReadTimeout)
	ids, err := queue.DueEmailIDs(read, workerBatchSize)
	if err == nil {
		err = read.Err()
	}
	cancel()
	if err != nil {
		reportFailure(err)
		return
	}
	for _, id := range ids[:min(len(ids), workerBatchSize)] {
		if ctx.Err() != nil {
			return
		}
		if _, duplicate := seen[id]; duplicate {
			continue
		}
		seen[id] = struct{}{}
		work, cancel := context.WithTimeout(ctx, workerWorkTimeout)
		fence, state, err := attempts.ClaimAndProcess(work, id)
		if err == nil {
			err = retryAcknowledged(work, attempts, clock, fence, state)
		}
		cancel()
		reportFailure(err)
	}
}

func retryAcknowledged(ctx context.Context, attempts AttemptProcessor, clock entity.Clock, fence entity.Fence, state entity.AttemptState) error {
	evidence := state.Outcome
	if ctx.Err() != nil || evidence == nil || evidence.Outcome != entity.TransientNotAccepted ||
		evidence.OutcomeRevision <= 0 || evidence.ContestCommittedAt.IsZero() {
		return ctx.Err()
	}
	if ValidateGranted(state.Decision) != nil || evidence.GrantID != state.Decision.Grant.ID ||
		!EqualBinding(evidence.Binding, state.Decision.Binding) || evidence.Binding.Fence != fence {
		return domain.ErrConflict
	}

	// Claim increments the delivery generation for each allocation. The store
	// also enforces its independent remaining budget when scheduling the retry.
	backoffCap := time.Second
	switch fence.Generation {
	case 1:
	case 2:
		backoffCap = 5 * time.Second
	default:
		return nil
	}
	next := clock.Now().Add(backoffCap - time.Duration(rand.Int64N(int64(backoffCap/5))))
	if !next.Before(state.Decision.Binding.StartsAt) {
		return nil
	}
	return attempts.ScheduleRetry(ctx, state.Decision, next)
}
