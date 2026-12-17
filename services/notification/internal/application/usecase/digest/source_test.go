package digest_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/testkit"
)

func TestDigestSourceReservationBeforeIO(t *testing.T) {
	for _, stage := range []string{"prepare", "reserve"} {
		t.Run(stage, func(t *testing.T) {
			clock := testkit.NewClock(dueUTC)
			store := newBatchStore(clock)
			uncertain := errors.New("uncertain storage outcome")
			if stage == "prepare" {
				store.prepareError = uncertain
			} else {
				store.reserveError = uncertain
			}
			counts := countReader(func(context.Context, uuid.UUID, time.Time) (digest.CountsEvidence, error) {
				t.Fatal("RPC started without confirmed durable reservation")
				return digest.CountsEvidence{}, nil
			})
			fanout := digest.NewFanout(newScheduler(t, clock, newTestLock()), counts, unavailableDirectory, store)
			runFanout(t, fanout, uncertain)
			if len(store.rpcBudgets) != 0 && stage == "prepare" {
				t.Fatal("reservation started after uncertain preparation")
			}
		})
	}
}

func TestDigestSourceRetainsBudgetAcrossRuns(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	store := newBatchStore(clock)
	op := rpcKey{date: dailyKey.Date, source: digest.CountsSource}
	var request uuid.UUID
	calls := 0
	counts := countReader(func(ctx context.Context, id uuid.UUID, due time.Time) (digest.CountsEvidence, error) {
		calls++
		if request == uuid.Nil {
			request = id
		}
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 2*time.Second || request != id || !due.Equal(dueUTC) ||
			store.rpcRequests[op] != id || store.rpcBudgets[op].total != calls {
			t.Fatal("RPC started with changed identity, no reservation, or excessive deadline")
		}
		return digest.CountsEvidence{}, domain.ErrUnavailable
	})
	attempt := func(want error) {
		runFanout(t, digest.NewFanout(newScheduler(t, clock, newTestLock()), counts, unavailableDirectory, store), want)
	}
	for i := 1; i <= 3; i++ {
		attempt(domain.ErrUnavailable)
		if i < 3 {
			attempt(domain.ErrUnavailable) // Reacquiring cannot refresh the 5-second operation.
		}
		if calls != i*3 {
			t.Fatalf("calls = %d after %d windows", calls, i)
		}
		clock.Advance(5 * time.Second)
	}
	attempt(domain.ErrDeadline)
	if calls != 9 || len(store.batches) != 0 {
		t.Fatal("exhausted request produced another call or an authoritative zero")
	}
}

func TestDigestSourceClampsOperationAndCutoff(t *testing.T) {
	for _, tc := range []struct {
		name      string
		now       time.Time
		remaining time.Duration
		wantCalls int
		want      error
	}{
		{"operation", dueUTC, time.Second, 3, domain.ErrUnavailable},
		{"cutoff", cutoffUTC.Add(-time.Second), time.Second, 1, domain.ErrDeadline},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock := testkit.NewClock(tc.now)
			store := newBatchStore(clock)
			calls := 0
			counts := countReader(func(ctx context.Context, id uuid.UUID, due time.Time) (digest.CountsEvidence, error) {
				calls++
				deadline, ok := ctx.Deadline()
				if !ok || ((calls == 3 || tc.name == "cutoff") && time.Until(deadline) > tc.remaining) {
					t.Fatal("call exceeded remaining operation or cutoff time")
				}
				clock.Advance(2 * time.Second)
				return digest.CountsEvidence{}, domain.ErrUnavailable
			})
			runFanout(t, digest.NewFanout(newScheduler(t, clock, newTestLock()), counts, unavailableDirectory, store), tc.want)
			if calls != tc.wantCalls {
				t.Fatalf("calls = %d, want %d", calls, tc.wantCalls)
			}
		})
	}
}

func TestDigestDirectoryLostReplyUsesSamePage(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	store := newBatchStore(clock)
	var requestID uuid.UUID
	calls := map[string]int{}
	directory := directoryReader(func(_ context.Context, id, snapshot uuid.UUID, due time.Time, token string) (digest.DirectoryPage, error) {
		calls[token]++
		key := rpcKey{date: dailyKey.Date, source: digest.DirectorySource, token: token}
		if store.rpcBudgets[key].total != calls[token] {
			t.Fatal("a page call was not reserved separately")
		}
		if requestID == uuid.Nil {
			requestID = id
		}
		if id != requestID || (token == "" && snapshot != uuid.Nil) ||
			(token != "" && (snapshot != directoryID || token != "next")) {
			t.Fatal("retry changed request, page, or snapshot binding")
		}
		if calls[token] == 1 {
			return digest.DirectoryPage{}, domain.ErrUnavailable
		}
		if token == "" {
			page := pageFor(id, due, firstReviewer)
			page.NextToken, page.Complete = "next", false
			return page, nil
		}
		return pageFor(id, due, otherReviewer), nil
	})
	runFanout(t, digest.NewFanout(newScheduler(t, clock, newTestLock()), fixedCounts(1, 0), directory, store), nil)
	batch := store.batches[dailyKey.Date]
	if calls[""] != 2 || calls["next"] != 2 || len(store.notices) != 2 ||
		!batch.Directory.ObservedAt.Equal(dueUTC.Add(2*time.Nanosecond)) ||
		!batch.Counts.ObservedAt.Equal(dueUTC.Add(time.Nanosecond)) {
		t.Fatal("stable recovery failed to freeze exact source observations and complete recipients")
	}
}

func TestDigestSourceLockLossCancelsRPC(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	store := newBatchStore(clock)
	lock := newTestLock()
	started, canceled := make(chan struct{}), make(chan struct{})
	counts := countReader(func(ctx context.Context, _ uuid.UUID, _ time.Time) (digest.CountsEvidence, error) {
		close(started)
		<-ctx.Done()
		close(canceled)
		return digest.CountsEvidence{}, ctx.Err()
	})
	fanout := digest.NewFanout(newScheduler(t, clock, lock), counts, unavailableDirectory, store)
	result := make(chan runResult, 1)
	go func() {
		admitted, err := fanout.RunDue(t.Context())
		result <- runResult{admitted, err}
	}()
	select {
	case <-started:
	case early := <-result:
		t.Fatalf("run exited without the RPC: %+v", early)
	}
	lock.lose(t, dailyKey)
	got := <-result
	if !got.started || !errors.Is(got.err, domain.ErrStaleFence) || len(store.batches) != 0 {
		t.Fatalf("result after lock loss = %+v", got)
	}
	select {
	case <-canceled:
	default:
		t.Fatal("in-flight RPC was not canceled")
	}
}

func TestDigestDirectoryCapacityNeverFreezesPartialPopulation(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	store := newBatchStore(clock)
	calls := 0
	directory := directoryReader(func(_ context.Context, id, _ uuid.UUID, due time.Time, _ string) (digest.DirectoryPage, error) {
		calls++
		page := pageFor(id, due)
		page.Complete, page.NextToken = false, fmt.Sprintf("page-%d", calls)
		return page, nil
	})
	runFanout(t, digest.NewFanout(newScheduler(t, clock, newTestLock()), fixedCounts(1, 0), directory, store), domain.ErrUnavailable)
	if calls != 100 || store.batches[dailyKey.Date].Directory != nil || len(store.attempted) != 0 {
		t.Fatal("over-capacity directory yielded a complete population or attempted an effect")
	}
}

func TestDigestFanoutRetainsAdmittedCommitObservedAfterCutoff(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	store := newBatchStore(clock)
	store.afterAdmission = func() { clock.Advance(16 * time.Minute) }
	store.lostReply[recipientKey(firstReviewer)] = true
	fanout := digest.NewFanout(newScheduler(t, clock, newTestLock()), fixedCounts(1, 0), fixedDirectory(firstReviewer, otherReviewer), store)
	runFanout(t, fanout, digest.ErrCommitUnresolved)
	delete(store.resolving, recipientKey(firstReviewer))
	got, err := fanout.Recover(t.Context(), recipientKey(firstReviewer))
	if err != nil || !got.Exists || !got.ObservedAt.Equal(dueUTC.Add(16*time.Minute)) ||
		len(store.attempted) != 1 || store.versions[firstReviewer] != 1 || store.versions[otherReviewer] != 0 {
		t.Fatalf("late observed result = %+v, err = %v, attempts = %d", got, err, len(store.attempted))
	}
	if started, err := fanout.RunDue(t.Context()); started || err != nil {
		t.Fatalf("cutoff started = %v, err = %v", started, err)
	}
}

func TestDigestLostReservationReplySurvivesRestart(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	store := newBatchStore(clock)
	op := rpcKey{date: dailyKey.Date, source: digest.CountsSource}
	calls := 0
	counts := countReader(func(ctx context.Context, id uuid.UUID, due time.Time) (digest.CountsEvidence, error) {
		calls++
		if store.rpcBudgets[op].total != 2 || id != store.rpcRequests[op] {
			t.Fatal("RPC started without the second confirmed reservation")
		}
		return fixedCounts(2, 1).Snapshot(ctx, id, due)
	})
	store.reserveError = domain.ErrUnavailable
	runFanout(t, digest.NewFanout(newScheduler(t, clock, newTestLock()), counts, unavailableDirectory, store), domain.ErrUnavailable)
	request := store.rpcRequests[op]
	if calls != 0 || request == uuid.Nil || store.rpcBudgets[op].total != 1 || len(store.batches) != 0 {
		t.Fatal("uncertain reservation was refunded, sent, or frozen")
	}
	store.reserveError = nil
	runFanout(t, digest.NewFanout(newScheduler(t, clock, newTestLock()), counts, fixedDirectory(firstReviewer), store), nil)
	runFanout(t, digest.NewFanout(newScheduler(t, clock, newTestLock()), unavailableCounts, unavailableDirectory, store), nil)
	batch := store.batches[dailyKey.Date]
	if calls != 1 || store.rpcBudgets[op].total != 2 || batch.Counts == nil || batch.Counts.RequestID != request ||
		len(store.notices) != 1 || store.versions[firstReviewer] != 1 {
		t.Fatal("restart changed request identity, call budget, or recipient effect")
	}
}
