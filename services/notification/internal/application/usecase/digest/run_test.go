package digest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/testkit"
)

func TestDigestRunDefersUntilNextWakeAfterSourceOutage(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	clock := testkit.NewClock(dueUTC)
	lock := newTestLock()
	store := newBatchStore(clock)
	calls := 0
	counts := countReader(func(ctx context.Context, request uuid.UUID, due time.Time) (digest.CountsEvidence, error) {
		calls++
		if calls <= 3 {
			return digest.CountsEvidence{}, domain.ErrUnavailable
		}
		return fixedCounts(0, 0).Snapshot(ctx, request, due)
	})
	fanout := digest.NewFanout(newScheduler(t, clock, lock), counts, unavailableDirectory, store)
	wake := make(chan time.Time)
	failures := make(chan error, 2)
	done := make(chan error, 1)
	go func() {
		done <- fanout.Run(ctx, wake, func(err error) { failures <- err })
	}()

	select {
	case err := <-failures:
		if !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("initial attempt: %v", err)
		}
	case <-ctx.Done():
		t.Fatal("startup did not attempt today's due work")
	}
	if calls != 3 {
		t.Fatalf("initial retry budget: %d calls", calls)
	}
	clock.Advance(time.Minute)
	select {
	case wake <- clock.Now():
	case <-ctx.Done():
		t.Fatal("worker did not wait for another wake")
	}
	close(wake)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal("worker did not join")
	}
	if calls != 4 || store.batches[dailyKey.Date].Counts == nil || len(store.notices) != 0 || len(lock.owners) != 0 {
		t.Fatal("next wake did not persist authoritative zero and release the lease")
	}
}

func TestDigestRunCancelsInFlightAuthorityAndJoins(t *testing.T) {
	bound, cancelBound := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancelBound()
	ctx, cancel := context.WithCancel(bound)
	defer cancel()
	clock := testkit.NewClock(dueUTC)
	lock := newTestLock()
	store := newBatchStore(clock)
	entered := make(chan struct{})
	released := make(chan struct{})
	counts := countReader(func(ctx context.Context, _ uuid.UUID, _ time.Time) (digest.CountsEvidence, error) {
		close(entered)
		<-ctx.Done()
		close(released)
		return digest.CountsEvidence{}, ctx.Err()
	})
	fanout := digest.NewFanout(newScheduler(t, clock, lock), counts, unavailableDirectory, store)
	wake := make(chan time.Time, 1)
	failures := make(chan error, 1)
	done := make(chan error, 1)
	go func() {
		done <- fanout.Run(ctx, wake, func(err error) { failures <- err })
	}()

	select {
	case <-entered:
	case <-bound.Done():
		t.Fatal("worker did not enter the authority call")
	}
	wake <- dueUTC
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("worker exit: %v", err)
		}
	case <-bound.Done():
		t.Fatal("cancellation did not join the worker")
	}
	select {
	case <-released:
	default:
		t.Fatal("worker returned while the RPC was still running")
	}
	if len(lock.owners) != 0 || len(lock.attempted) != 1 || len(failures) != 0 {
		t.Fatal("shutdown leaked its lease, restarted a run, or reported cancellation as a failure")
	}
}
