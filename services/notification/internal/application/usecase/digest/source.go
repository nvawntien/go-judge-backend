package digest

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

const (
	CallTimeout       = 2 * time.Second
	operationTimeout  = 5 * time.Second
	callsPerOperation = 3
	callsAcrossRuns   = 9
	MaxExactCount     = 1<<53 - 1
	MaxPageSize       = 100
	MaxPageTokenBytes = 4096
)

type CountsEvidence struct {
	entity.CountsSnapshot
	ObservedAt time.Time
}

type DirectoryPage struct {
	entity.RecipientPage
	ObservedAt time.Time
}

type CountsReader interface {
	Snapshot(context.Context, uuid.UUID, time.Time) (CountsEvidence, error)
}

type DirectoryReader interface {
	ListSnapshot(context.Context, uuid.UUID, uuid.UUID, time.Time, string) (DirectoryPage, error)
}

type Source string

const (
	CountsSource    Source = "counts"
	DirectorySource Source = "directory"
)

type CallReservation struct {
	RequestID uuid.UUID
	Ordinal   int
	Deadline  time.Time
}

// SourceWindow validates the native due time and supplies the exclusive expiry.
func SourceWindow(due time.Time) (Window, error) {
	location, err := time.LoadLocation(digestZone)
	if err != nil {
		return Window{}, err
	}
	window := windowFor(due.In(location))
	if !due.Equal(window.DueAt) {
		return Window{}, domain.ErrConflict
	}
	return window, nil
}

func (w Window) ValidateObservation(observed, expires time.Time) error {
	if observed.Before(w.DueAt) || !observed.Before(expires) || !expires.Equal(w.CutoffAt) {
		return domain.ErrConflict
	}
	return nil
}

// SourceCallContext limits an individual adapter call, including direct use
// outside Fanout. The caller can impose its earlier durable reservation limit.
func SourceCallContext(ctx context.Context, clock entity.Clock, window Window) (context.Context, context.CancelFunc, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	now := clock.Now()
	if !window.contains(now) {
		return nil, nil, domain.ErrDeadline
	}
	ctx, cancel := context.WithTimeout(ctx, min(CallTimeout, window.CutoffAt.Sub(now)))
	return ctx, cancel, nil
}

func readSource[T any](run Run, store BatchStore, source Source, token string, read func(context.Context, uuid.UUID) (T, error)) (T, error) {
	var zero T
	if err := run.Admit(); err != nil {
		return zero, err
	}
	window := run.Window()
	start := run.clock.Now()
	duration := min(operationTimeout, window.CutoffAt.Sub(start))
	end := start.Add(duration)
	ctx, cancel := context.WithTimeout(run.Context(), duration)
	defer cancel()
	wantID := dailyID(window.Date, string(source))
	for range callsPerOperation {
		if err := run.Admit(); err != nil {
			return zero, err
		}
		if ctx.Err() != nil || !run.clock.Now().Before(end) {
			return zero, domain.ErrUnavailable
		}
		// Only confirmed committed preparation and reservation permit a call.
		id, err := store.PrepareRequest(ctx, run, source)
		if err != nil {
			return zero, err
		}
		if id != wantID {
			return zero, domain.ErrConflict
		}
		reservation, err := store.ReserveCall(ctx, run, source, token)
		if err != nil {
			return zero, err
		}
		if reservation.RequestID != id || reservation.Ordinal < 1 || reservation.Ordinal > callsAcrossRuns || reservation.Deadline.IsZero() {
			return zero, domain.ErrConflict
		}
		if err := run.Admit(); err != nil {
			return zero, err
		}
		now := run.clock.Now()
		remaining := min(CallTimeout, end.Sub(now), reservation.Deadline.Sub(now))
		if ctx.Err() != nil || remaining <= 0 {
			return zero, domain.ErrUnavailable
		}
		callCtx, done := context.WithTimeout(ctx, remaining)
		value, err := read(callCtx, id)
		callErr := callCtx.Err()
		done()
		if fence := run.Admit(); fence != nil {
			return zero, fence
		}
		if err == nil && callErr == nil && run.clock.Now().Before(now.Add(remaining)) {
			return value, nil
		}
		if err != nil && !errors.Is(err, domain.ErrUnavailable) && !errors.Is(err, context.DeadlineExceeded) {
			return zero, err
		}
	}
	return zero, domain.ErrUnavailable
}
