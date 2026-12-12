package digest

import (
	"context"
	"errors"
	"time"
	_ "time/tzdata" // The Notification image has no system zoneinfo.

	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

const (
	digestZone = "Asia/Ho_Chi_Minh"
	digestKind = "moderator_daily"
)

type Window struct {
	Date     string
	DueAt    time.Time
	CutoffAt time.Time
}

func (w Window) contains(now time.Time) bool {
	return !now.Before(w.DueAt) && now.Before(w.CutoffAt)
}

type LockKey struct {
	Kind string
	Date string
}

type RunLock interface {
	// TryAcquire returns a nil lease and no error if another run owns the key.
	TryAcquire(context.Context, LockKey) (Lease, error)
}

type Lease interface {
	// Lost closes when the run no longer owns the lock.
	Lost() <-chan struct{}
	// Release cleans up this lease, including after lock loss.
	Release() error
}

type Scheduler struct {
	clock    entity.Clock
	lock     RunLock
	location *time.Location
}

func NewScheduler(clock entity.Clock, lock RunLock) (*Scheduler, error) {
	location, err := time.LoadLocation(digestZone)
	if err != nil {
		return nil, err
	}
	return &Scheduler{clock: clock, lock: lock, location: location}, nil
}

func (s *Scheduler) windowFor(instant time.Time) Window {
	return windowFor(instant.In(s.location))
}

func windowFor(local time.Time) Window {
	year, month, day := local.Date()
	return Window{
		Date:     local.Format(time.DateOnly),
		DueAt:    time.Date(year, month, day, 9, 0, 0, 0, local.Location()),
		CutoffAt: time.Date(year, month, day, 9, 15, 0, 0, local.Location()),
	}
}

// RunDue attempts today's window once and reports whether work started.
// Work must finish using the lease before returning.
func (s *Scheduler) RunDue(ctx context.Context, work func(Run) error) (started bool, err error) {
	if cause := context.Cause(ctx); cause != nil {
		return false, cause
	}
	now := s.clock.Now()
	window := s.windowFor(now)
	if !window.contains(now) {
		return false, nil
	}

	windowCtx, stopWindow := context.WithTimeoutCause(ctx, window.CutoffAt.Sub(now), domain.ErrDeadline)
	defer stopWindow()
	lease, err := s.lock.TryAcquire(windowCtx, LockKey{Kind: digestKind, Date: window.Date})
	if err != nil || lease == nil {
		return false, runError(windowCtx, err)
	}
	defer func() {
		if releaseErr := lease.Release(); releaseErr != nil {
			err = errors.Join(err, releaseErr)
		}
	}()

	runCtx, cancelRun := context.WithCancelCause(windowCtx)
	lost := lease.Lost()
	watchDone := make(chan struct{})
	go func() {
		defer close(watchDone)
		select {
		case <-lost:
			cancelRun(domain.ErrStaleFence)
		case <-runCtx.Done():
		}
	}()
	defer func() {
		cancelRun(nil)
		<-watchDone
	}()

	run := Run{ctx: runCtx, window: window, clock: s.clock, lease: lease, lost: lost}
	if err := run.Admit(); err != nil {
		return false, err
	}
	err = work(run)
	if err == nil {
		err = run.Admit()
	}
	return true, runError(runCtx, err)
}

type Run struct {
	ctx    context.Context
	window Window
	clock  entity.Clock
	lease  Lease
	lost   <-chan struct{}
}

func (r Run) Context() context.Context { return r.ctx }
func (r Run) Window() Window           { return r.window }
func (r Run) Lease() Lease             { return r.lease }

// Admit checks each new operation. It is an in-process guard for starting work.
func (r Run) Admit() error {
	if cause := context.Cause(r.ctx); cause != nil {
		return cause
	}
	if !r.window.contains(r.clock.Now()) {
		return domain.ErrDeadline
	}
	select {
	case <-r.lost:
		return domain.ErrStaleFence
	default:
	}
	return nil
}

func runError(ctx context.Context, err error) error {
	if err == nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		if cause := context.Cause(ctx); cause != nil {
			return cause
		}
	}
	return err
}
