package digest_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

var (
	dueUTC    = time.Date(2026, 12, 8, 2, 0, 0, 0, time.UTC)
	cutoffUTC = dueUTC.Add(15 * time.Minute)
	dailyKey  = digest.LockKey{Kind: "moderator_daily", Date: "2026-12-08"}
)

func TestDigestWindow(t *testing.T) {
	for _, test := range []struct {
		name string
		now  time.Time
		due  bool
	}{
		{"08:59:59", dueUTC.Add(-time.Second), false},
		{"09:00", dueUTC, true},
		{"09:14:59", cutoffUTC.Add(-time.Second), true},
		{"09:15", cutoffUTC, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			lock := newTestLock()
			scheduler := newScheduler(t, testkit.NewClock(test.now), lock)
			called := false
			started, err := scheduler.RunDue(t.Context(), func(run digest.Run) error {
				called = true
				window := run.Window()
				if window.Date != dailyKey.Date || window.DueAt.Location().String() != "Asia/Ho_Chi_Minh" ||
					!window.DueAt.Equal(dueUTC) || !window.CutoffAt.Equal(cutoffUTC) {
					t.Fatalf("unexpected local digest window: %+v", window)
				}
				return run.Admit()
			})
			if err != nil || started != test.due || called != test.due {
				t.Fatalf("started = %v, called = %v, err = %v", started, called, err)
			}
			var want []digest.LockKey
			if test.due {
				want = []digest.LockKey{dailyKey}
			}
			if !slices.Equal(lock.attempted, want) {
				t.Fatalf("lock attempts = %v, want %v", lock.attempted, want)
			}
		})
	}
}

func TestDigestCalendarBoundariesAndNoBacklog(t *testing.T) {
	// Midnight in Viet Nam is 17:00 UTC on the previous day.
	clock := testkit.NewClock(dueUTC.Add(-9*time.Hour - time.Second))
	lock := newTestLock()
	scheduler := newScheduler(t, clock, lock)
	var dates []string
	work := func(run digest.Run) error {
		dates = append(dates, run.Window().Date)
		return nil
	}
	if started, err := scheduler.RunDue(t.Context(), work); started || err != nil {
		t.Fatalf("started = %v, err = %v just before Viet Nam midnight", started, err)
	}
	for _, advance := range []time.Duration{time.Second, 7*time.Hour - time.Second, time.Second} {
		clock.Advance(advance)
		if started, err := scheduler.RunDue(t.Context(), work); started || err != nil {
			t.Fatalf("started = %v, err = %v at calendar boundary %v", started, err, clock.Now())
		}
	}
	if len(lock.attempted) != 0 {
		t.Fatal("a calendar boundary attempted a lock outside the window")
	}

	// Restart at today's due time with a clock that displays the prior date.
	priorDateZone := time.FixedZone("UTC-05", -5*60*60)
	scheduler = newScheduler(t, testkit.NewClock(dueUTC.In(priorDateZone)), lock)
	if started, err := scheduler.RunDue(t.Context(), work); !started || err != nil {
		t.Fatalf("started = %v, err = %v at today's due time", started, err)
	}
	if !slices.Equal(dates, []string{dailyKey.Date}) || !slices.Equal(lock.attempted, []digest.LockKey{dailyKey}) {
		t.Fatalf("expected only today's local date, got %v and lock attempts %v", dates, lock.attempted)
	}
}

func TestDigestAdvisoryLock(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	lock := newTestLock()
	first := newScheduler(t, clock, lock)
	second := newScheduler(t, clock, lock)
	entered := make(chan struct{})
	finish := make(chan struct{})
	result := make(chan runResult, 1)
	go func() {
		started, err := first.RunDue(t.Context(), func(run digest.Run) error {
			close(entered)
			select {
			case <-finish:
				return nil
			case <-run.Context().Done():
				return run.Context().Err()
			}
		})
		result <- runResult{started, err}
	}()
	select {
	case <-entered:
	case early := <-result:
		t.Fatalf("first run returned early: %+v", early)
	}
	if started, err := second.RunDue(t.Context(), func(digest.Run) error {
		t.Error("second controller entered while the first held the lock")
		return nil
	}); started || err != nil {
		t.Fatalf("contending controller started = %v, err = %v", started, err)
	}
	close(finish)
	if got := <-result; !got.started || got.err != nil {
		t.Fatalf("first run failed: %+v", got)
	}
	if started, err := second.RunDue(t.Context(), func(run digest.Run) error { return run.Admit() }); !started || err != nil {
		t.Fatalf("same-day reacquisition started = %v, err = %v", started, err)
	}
}

func TestDigestLockLossCancelsWork(t *testing.T) {
	for _, stage := range []string{"RPC", "effect"} {
		t.Run(stage, func(t *testing.T) {
			clock := testkit.NewClock(dueUTC)
			lock := newTestLock()
			scheduler := newScheduler(t, clock, lock)
			entered := make(chan digest.Run, 1)
			result := make(chan runResult, 1)
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			go func() {
				started, err := scheduler.RunDue(ctx, func(run digest.Run) error {
					entered <- run
					<-run.Context().Done()
					return run.Context().Err()
				})
				result <- runResult{started, err}
			}()
			var run digest.Run
			select {
			case run = <-entered:
			case early := <-result:
				t.Fatalf("run returned early: %+v", early)
			}
			lock.lose(t, dailyKey)
			if err := run.Admit(); !errors.Is(err, domain.ErrStaleFence) {
				t.Fatalf("post-loss admission = %v, want stale fence", err)
			}
			if got := <-result; !got.started || !errors.Is(got.err, domain.ErrStaleFence) {
				t.Fatalf("in-flight %s was not cancelled on loss: %+v", stage, got)
			}
			restarted := newScheduler(t, clock, lock)
			if started, err := restarted.RunDue(t.Context(), func(next digest.Run) error {
				if !errors.Is(run.Admit(), domain.ErrStaleFence) {
					t.Fatal("reacquisition revived the old run")
				}
				return next.Admit()
			}); !started || err != nil {
				t.Fatalf("restart started = %v, err = %v", started, err)
			}
		})
	}
}

func TestDigestCutoffCancelsInFlightWork(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		clock := elapsedClock{base: cutoffUTC.Add(-time.Second), start: time.Now()}
		scheduler := newScheduler(t, clock, newTestLock())
		started, err := scheduler.RunDue(t.Context(), func(run digest.Run) error {
			if err := run.Admit(); err != nil {
				t.Fatal(err)
			}
			<-run.Context().Done()
			if !clock.Now().Equal(cutoffUTC) || !errors.Is(run.Admit(), domain.ErrDeadline) {
				t.Fatal("the cutoff did not cancel work and stop new admission")
			}
			return run.Context().Err()
		})
		if !started || !errors.Is(err, domain.ErrDeadline) {
			t.Fatalf("started = %v, err = %v, want deadline", started, err)
		}
	})
}

func TestDigestRechecksWindowAfterLockAcquisition(t *testing.T) {
	clock := testkit.NewClock(cutoffUTC.Add(-time.Second))
	lock := newTestLock()
	scheduler := newScheduler(t, clock, lockFunc(func(ctx context.Context, key digest.LockKey) (digest.Lease, error) {
		lease, err := lock.TryAcquire(ctx, key)
		clock.Advance(time.Second)
		return lease, err
	}))
	started, err := scheduler.RunDue(t.Context(), func(digest.Run) error {
		t.Error("work began after cutoff")
		return nil
	})
	if started || !errors.Is(err, domain.ErrDeadline) || len(lock.owners) != 0 {
		t.Fatalf("started = %v, err = %v, remaining owners = %d", started, err, len(lock.owners))
	}
}

func TestDigestUnavailableWorkCanRetryWithinWindow(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	lock := newTestLock()
	fail := true
	scheduler := newScheduler(t, clock, lockFunc(func(ctx context.Context, key digest.LockKey) (digest.Lease, error) {
		if fail {
			return nil, domain.ErrUnavailable
		}
		return lock.TryAcquire(ctx, key)
	}))
	work := func(digest.Run) error { return domain.ErrUnavailable }
	if started, err := scheduler.RunDue(t.Context(), work); started || !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("lock unavailable started = %v, err = %v", started, err)
	}
	fail = false
	if started, err := scheduler.RunDue(t.Context(), work); !started || !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("source unavailable started = %v, err = %v", started, err)
	}
	if started, err := scheduler.RunDue(t.Context(), func(run digest.Run) error { return run.Admit() }); !started || err != nil {
		t.Fatalf("retry started = %v, err = %v", started, err)
	}
}

type runResult struct {
	started bool
	err     error
}

type elapsedClock struct {
	base  time.Time
	start time.Time
}

func (c elapsedClock) Now() time.Time { return c.base.Add(time.Since(c.start)) }

type lockFunc func(context.Context, digest.LockKey) (digest.Lease, error)

func (f lockFunc) TryAcquire(ctx context.Context, key digest.LockKey) (digest.Lease, error) {
	return f(ctx, key)
}

type testLock struct {
	mu        sync.Mutex
	owners    map[digest.LockKey]*testLease
	attempted []digest.LockKey
}

func newTestLock() *testLock { return &testLock{owners: make(map[digest.LockKey]*testLease)} }

func (l *testLock) TryAcquire(ctx context.Context, key digest.LockKey) (digest.Lease, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	l.attempted = append(l.attempted, key)
	if l.owners[key] != nil {
		return nil, nil
	}
	lease := &testLease{lock: l, key: key, lost: make(chan struct{})}
	l.owners[key] = lease
	return lease, nil
}

func (l *testLock) lose(t *testing.T, key digest.LockKey) {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	lease := l.owners[key]
	if lease == nil {
		t.Fatal("no lease for the requested key")
	}
	delete(l.owners, key)
	close(lease.lost)
}

type testLease struct {
	lock *testLock
	key  digest.LockKey
	lost chan struct{}
}

func (l *testLease) Lost() <-chan struct{} { return l.lost }

func (l *testLease) Release() error {
	l.lock.mu.Lock()
	defer l.lock.mu.Unlock()
	if l.lock.owners[l.key] == l {
		delete(l.lock.owners, l.key)
	}
	return nil
}

func newScheduler(t *testing.T, clock entity.Clock, lock digest.RunLock) *digest.Scheduler {
	t.Helper()
	scheduler, err := digest.NewScheduler(clock, lock)
	if err != nil {
		t.Fatal(err)
	}
	return scheduler
}
