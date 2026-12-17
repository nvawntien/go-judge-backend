package digest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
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

// A lost COMMIT response can be reported by PostgreSQL as ErrUnavailable even
// when the transaction committed. Only the independent primary lookup settles it.
type uncertainRecipientStore struct {
	*memoryBatchStore
	onLost func()
	lookup func(context.Context, digest.RecipientKey) (digest.RecipientResult, error)
}

func (s *uncertainRecipientStore) CommitRecipient(run digest.Run, effect entity.Effect) (digest.RecipientResult, error) {
	result, err := s.memoryBatchStore.CommitRecipient(run, effect)
	if errors.Is(err, digest.ErrCommitUnresolved) {
		s.onLost()
		return digest.RecipientResult{}, domain.ErrUnavailable
	}
	return result, err
}

func (s *uncertainRecipientStore) ResolveRecipient(ctx context.Context, key digest.RecipientKey) (digest.RecipientResult, error) {
	return s.lookup(ctx, key)
}

func TestDigestRunReconcilesLostReplyAfterCutoff(t *testing.T) {
	for _, outcome := range []struct {
		name      string
		committed bool
	}{
		{"commit", true}, {"rollback", false},
	} {
		t.Run(outcome.name, func(t *testing.T) {
			clock := testkit.NewClock(dueUTC)
			lock := newTestLock()
			store := newBatchStore(clock)
			key := recipientKey(firstReviewer)
			store.lostReply[key] = outcome.committed
			// Simulate crossing cutoff before the caller receives its reply.
			adapter := &uncertainRecipientStore{memoryBatchStore: store, onLost: func() { clock.Advance(15 * time.Minute) }}
			observations := 0
			adapter.lookup = func(ctx context.Context, got digest.RecipientKey) (digest.RecipientResult, error) {
				observations++
				deadline, ok := ctx.Deadline()
				if !ok || time.Until(deadline) > digest.CallTimeout || ctx.Err() != nil || len(lock.owners) != 0 || got != key || !clock.Now().Equal(cutoffUTC) {
					t.Fatal("recovery lacked a bounded independent context, correct key or released session")
				}
				if observations == 1 {
					return digest.RecipientResult{}, domain.ErrUnavailable
				}
				delete(store.resolving, key)
				result, err := store.ResolveRecipient(ctx, key)
				if err != nil || result.Exists != outcome.committed || !result.ObservedAt.Equal(cutoffUTC) {
					t.Fatal("recovery did not classify the primary outcome at cutoff")
				}
				return result, err
			}
			fanout := digest.NewFanout(newScheduler(t, clock, lock), fixedCounts(1, 2), fixedDirectory(firstReviewer, otherReviewer), adapter)
			wake := make(chan time.Time, 2)
			wake <- cutoffUTC
			wake <- cutoffUTC
			close(wake)
			failures := 0
			err := fanout.Run(t.Context(), wake, func(err error) {
				failures++
				if !errors.Is(err, digest.ErrCommitUnresolved) || !errors.Is(err, domain.ErrUnavailable) {
					t.Fatal("lost primary evidence was not reported as unresolved")
				}
			})
			if err != nil || failures != 1 || observations != 2 || len(lock.attempted) != 1 || len(store.attempted) != 1 {
				t.Fatalf("run=%v failures=%d reads=%d locks=%d attempts=%d", err, failures, observations, len(lock.attempted), len(store.attempted))
			}
			if (store.versions[firstReviewer] == 1) != outcome.committed || store.versions[otherReviewer] != 0 {
				t.Fatal("recovery changed the original outcome or started a new effect")
			}
		})
	}
}

func TestDigestRunUnresolvedPriorDateDoesNotBlockNewWindow(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	lock := newTestLock()
	store := newBatchStore(clock)
	store.lostReply[recipientKey(firstReviewer)] = true
	fanout := digest.NewFanout(newScheduler(t, clock, lock), fixedCounts(1, 2), fixedDirectory(firstReviewer), store)
	wake := make(chan time.Time, 1)
	wake <- dueUTC.Add(24 * time.Hour)
	close(wake)
	failures := 0
	err := fanout.Run(t.Context(), wake, func(err error) {
		if !errors.Is(err, digest.ErrCommitUnresolved) {
			t.Fatal(err)
		}
		failures++
		clock.Advance(24 * time.Hour)
	})
	if err != nil || failures != 1 || len(store.attempted) != 2 || len(store.notices) != 2 || store.versions[firstReviewer] != 2 {
		t.Fatal("old uncertainty blocked today's independent batch or duplicated yesterday's effect")
	}
}

func TestDigestRunShutdownReconcilesPendingCommit(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		committed, unavailable bool
	}{
		{"committed", true, false},
		{"rolled_back", false, false},
		{"primary_unavailable", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			clock := testkit.NewClock(dueUTC)
			lock := newTestLock()
			store := newBatchStore(clock)
			key := recipientKey(firstReviewer)
			store.lostReply[key] = tc.committed
			adapter := &uncertainRecipientStore{memoryBatchStore: store, onLost: func() {
				clock.Advance(15 * time.Minute)
				cancel()
			}}
			reads := 0
			adapter.lookup = func(lookup context.Context, got digest.RecipientKey) (digest.RecipientResult, error) {
				reads++
				deadline, ok := lookup.Deadline()
				if !ok || time.Until(deadline) > digest.CallTimeout || lookup.Err() != nil || ctx.Err() == nil ||
					len(lock.owners) != 0 || got != key || !clock.Now().Equal(cutoffUTC) {
					t.Fatal("shutdown recovery must use a bounded primary lookup after lease release")
				}
				if tc.unavailable {
					return digest.RecipientResult{}, domain.ErrUnavailable
				}
				delete(store.resolving, key)
				result, err := store.ResolveRecipient(lookup, key)
				if err != nil || result.Exists != tc.committed {
					t.Fatal("shutdown lost the actual outcome")
				}
				return result, err
			}
			fanout := digest.NewFanout(newScheduler(t, clock, lock), fixedCounts(1, 2), fixedDirectory(firstReviewer, otherReviewer), adapter)
			reports := 0
			err := fanout.Run(ctx, make(chan time.Time), func(err error) {
				if !errors.Is(err, digest.ErrCommitUnresolved) {
					t.Fatal("unexpected shutdown report")
				}
				reports++
			})
			if reads != 1 || !errors.Is(err, context.Canceled) || errors.Is(err, digest.ErrCommitUnresolved) != tc.unavailable ||
				(reports == 1) != tc.unavailable || reports > 1 {
				t.Fatalf("shutdown reads=%d reports=%d err=%v", reads, reports, err)
			}
			if len(lock.attempted) != 1 || len(store.attempted) != 1 ||
				(store.versions[firstReviewer] == 1) != tc.committed || store.versions[otherReviewer] != 0 {
				t.Fatal("shutdown retried or changed an effect")
			}
		})
	}
}
