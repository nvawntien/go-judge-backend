package stream

import (
	"context"
	"errors"
	"math"
	"slices"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/uuid"

	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/testkit"
)

type versionsFunc func(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error)

func (f versionsFunc) Versions(ctx context.Context, owners []uuid.UUID) (map[uuid.UUID]int64, error) {
	return f(ctx, owners)
}

func testHub(t *testing.T, reader VersionReader, revocations auth.Revocations, limits Limits) *Hub {
	t.Helper()
	hub, err := NewHub(reader, testkit.NewClock(time.Unix(300, 0)), revocations, limits)
	if err != nil {
		t.Fatal(err)
	}
	return hub
}

func subscribe(t *testing.T, hub *Hub, ctx context.Context, actor auth.Actor, version int64) *Subscription {
	t.Helper()
	sub, err := hub.Subscribe(ctx, actor, version)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(sub.Close)
	return sub.(*Subscription)
}

func next(t *testing.T, sub *Subscription, version int64, wantErr error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	got, err := sub.Next(ctx)
	if got != version || !errors.Is(err, wantErr) {
		t.Fatalf("next version = %d, error = %v, want %d / %v", got, err, version, wantErr)
	}
}

func await[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	select {
	case value := <-ch:
		return value
	case <-ctx.Done():
		t.Fatal("timed out waiting for deterministic poll step")
		var zero T
		return zero
	}
}

func TestPollingOneReadPerOwnerCoalescesCommittedVersions(t *testing.T) {
	user := testkit.Actor()
	mod := user
	mod.Role = auth.Moderator
	other := user
	other.UserID = uuid.UUID{2}

	committed := map[uuid.UUID]int64{user.UserID: 3, other.UserID: 10}
	calls := 0
	hub := testHub(t, versionsFunc(func(_ context.Context, owners []uuid.UUID) (map[uuid.UUID]int64, error) {
		calls++
		if len(owners) != 2 || !slices.Contains(owners, user.UserID) || !slices.Contains(owners, other.UserID) {
			t.Errorf("expected one read per owner, got %v", owners)
		}
		return committed, nil
	}), new(testkit.Revocations), DefaultLimits())

	first := subscribe(t, hub, t.Context(), user, 3)
	second := subscribe(t, hub, t.Context(), mod, 3)
	third := subscribe(t, hub, t.Context(), user, 3)
	foreign := subscribe(t, hub, t.Context(), other, 10)

	// A simulated rolled-back write leaves the durable reader unchanged.
	hub.poll(t.Context())
	if len(first.updates)+len(second.updates)+len(third.updates)+len(foreign.updates) != 0 {
		t.Fatal("unchanged committed watermarks produced a signal")
	}

	// Simulate commits elsewhere reaching the durable authority without local wakeups.
	committed[user.UserID] = 4
	hub.poll(t.Context())
	committed[user.UserID] = math.MaxInt64
	committed[other.UserID] = 11
	hub.poll(t.Context())

	for _, sub := range []*Subscription{first, second, third} {
		if len(sub.updates) != 1 {
			t.Fatal("expected exactly one pending version per tab")
		}
		next(t, sub, math.MaxInt64, nil)
	}
	next(t, foreign, 11, nil)
	if calls != 3 {
		t.Fatalf("batch reads = %d, want 3 for three ticks", calls)
	}

	// Even if the group already observed the commit, a later subscriber whose
	// initial snapshot missed it gets the current version on the next poll.
	first.Close()
	late := subscribe(t, hub, t.Context(), user, 4)
	hub.poll(t.Context())
	next(t, late, math.MaxInt64, nil)
	if len(second.updates)+len(third.updates)+len(foreign.updates) != 0 {
		t.Fatal("unchanged versions were re-enqueued")
	}
}

func TestPollingChecksEachSessionInsteadOfSharingAuthorization(t *testing.T) {
	old := testkit.Actor()
	old.Role = auth.Moderator
	fresh := old
	fresh.Role, fresh.SessionIAT = auth.User, 250
	result := map[uuid.UUID]int64{old.UserID: 2}
	revocations := new(testkit.Revocations)
	hub := testHub(t, versionsFunc(func(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error) {
		return result, nil
	}), revocations, DefaultLimits())
	older := subscribe(t, hub, t.Context(), old, 0)
	current := subscribe(t, hub, t.Context(), fresh, 0)
	hub.poll(t.Context())

	revocations.Set(150, false)
	next(t, older, 0, domain.ErrUnauthenticated)
	next(t, current, 2, nil)
	result[old.UserID] = 3
	hub.poll(t.Context())
	revocations.Set(0, true)
	next(t, current, 0, domain.ErrUnavailable)
	if hub.count != 0 || len(hub.groups) != 0 {
		t.Fatal("failed authorizations left polling state behind")
	}
}

func TestPollingAdmissionCapsAndReleasesCanceledConnection(t *testing.T) {
	limits := DefaultLimits()
	if limits != (Limits{Interval: 2 * time.Second, Connections: 100, PerOwner: 3, Workers: 4, BatchSize: 100}) {
		t.Fatalf("defaults = %+v", limits)
	}
	hub := testHub(t, versionsFunc(func(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error) {
		return nil, nil
	}), new(testkit.Revocations), limits)
	owner := testkit.Actor()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	first := subscribe(t, hub, ctx, owner, 0)
	subscribe(t, hub, t.Context(), owner, 0)
	subscribe(t, hub, t.Context(), owner, 0)
	if _, err := hub.Subscribe(t.Context(), owner, 0); !errors.Is(err, outbound.ErrStreamCapacity) {
		t.Fatalf("per-owner cap was not enforced: %v", err)
	}

	for i := 0; i < limits.Connections-limits.PerOwner; i++ {
		another := owner
		another.UserID = uuid.UUID{byte(i + 1), 1}
		subscribe(t, hub, t.Context(), another, 0)
	}
	extra := owner
	extra.UserID = uuid.UUID{1, 2}
	if _, err := hub.Subscribe(t.Context(), extra, 0); !errors.Is(err, outbound.ErrStreamCapacity) {
		t.Fatalf("replica cap was not enforced: %v", err)
	}
	cancel()
	await(t, first.done)
	subscribe(t, hub, t.Context(), extra, 0)
}

func TestPollingBoundsWorkersBatchSizeAndReadsEachOwnerOnce(t *testing.T) {
	limits := DefaultLimits()
	limits.BatchSize = 2
	calls := make(chan []uuid.UUID, 12)
	allow := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-allow:
		default:
			close(allow)
		}
	})
	var concurrent, peak atomic.Int32
	hub := testHub(t, versionsFunc(func(ctx context.Context, owners []uuid.UUID) (map[uuid.UUID]int64, error) {
		current := concurrent.Add(1)
		defer concurrent.Add(-1)
		for old := peak.Load(); current > old; old = peak.Load() {
			if peak.CompareAndSwap(old, current) {
				break
			}
		}
		calls <- slices.Clone(owners)
		select {
		case <-allow:
			return nil, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}), new(testkit.Revocations), limits)
	for i := range 12 {
		actor := testkit.Actor()
		actor.UserID = uuid.UUID{byte(i + 1)}
		subscribe(t, hub, t.Context(), actor, 0)
	}

	done := make(chan struct{})
	go func() { hub.poll(t.Context()); close(done) }()
	all := make(map[uuid.UUID]bool)
	collect := func() {
		t.Helper()
		batch := await(t, calls)
		if len(batch) != limits.BatchSize {
			t.Fatalf("batch size = %d", len(batch))
		}
		for _, id := range batch {
			if all[id] {
				t.Fatal("owner polled twice in one cycle")
			}
			all[id] = true
		}
	}
	for range limits.Workers {
		collect()
	}
	close(allow)
	await(t, done)
	for len(calls) > 0 {
		collect()
	}
	if peak.Load() != int32(limits.Workers) || concurrent.Load() != 0 || len(all) != 12 {
		t.Fatalf("invalid batch execution: peak=%d active=%d owners=%d", peak.Load(), concurrent.Load(), len(all))
	}
}

func TestPollingDropsCanceledOwnerGenerationAndJoinsOnShutdown(t *testing.T) {
	actor := testkit.Actor()
	begun := make(chan context.Context, 1)
	var calls atomic.Int32
	hub := testHub(t, versionsFunc(func(ctx context.Context, _ []uuid.UUID) (map[uuid.UUID]int64, error) {
		if calls.Add(1) == 1 {
			begun <- ctx
			<-ctx.Done()
			return map[uuid.UUID]int64{actor.UserID: 99}, nil
		}
		return map[uuid.UUID]int64{actor.UserID: 5}, nil
	}), new(testkit.Revocations), DefaultLimits())

	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	ticks := make(chan time.Time, 1)
	stopped := make(chan error, 1)
	go func() { stopped <- hub.run(ctx, ticks) }()
	first := subscribe(t, hub, t.Context(), actor, 0)
	ticks <- time.Time{}
	readCtx := await(t, begun)
	first.Close()
	await(t, readCtx.Done())

	replacement := subscribe(t, hub, t.Context(), actor, 0)
	ticks <- time.Time{}
	next(t, replacement, 5, nil)
	cancel()
	if err := await(t, stopped); !errors.Is(err, context.Canceled) {
		t.Fatalf("run shutdown = %v", err)
	}
	next(t, replacement, 0, context.Canceled)
	if calls.Load() != 2 || len(hub.groups) != 0 || hub.count != 0 {
		t.Fatal("polling state survived shutdown")
	}
}

func TestPollingCancelsPartOfBatchWithoutDisruptingOtherOwner(t *testing.T) {
	first, second := testkit.Actor(), testkit.Actor()
	second.UserID = uuid.UUID{2}
	begun := make(chan context.Context, 1)
	allow := make(chan struct{})
	hub := testHub(t, versionsFunc(func(ctx context.Context, _ []uuid.UUID) (map[uuid.UUID]int64, error) {
		begun <- ctx
		select {
		case <-allow:
			return map[uuid.UUID]int64{first.UserID: 8, second.UserID: 9}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}), new(testkit.Revocations), DefaultLimits())
	one := subscribe(t, hub, t.Context(), first, 0)
	two := subscribe(t, hub, t.Context(), second, 0)
	done := make(chan struct{})
	go func() { hub.poll(t.Context()); close(done) }()
	readCtx := await(t, begun)
	one.Close()
	if err := readCtx.Err(); err != nil {
		t.Fatalf("canceling owner canceled the other owner's read: %v", err)
	}
	close(allow)
	await(t, done)
	next(t, one, 0, context.Canceled)
	next(t, two, 9, nil)
}

func TestPollingOutageRetiresSubscribersWithPendingUpdates(t *testing.T) {
	actor := testkit.Actor()
	var fail bool
	hub := testHub(t, versionsFunc(func(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error) {
		if fail {
			return nil, errors.New("raw database outage")
		}
		return map[uuid.UUID]int64{actor.UserID: 9}, nil
	}), new(testkit.Revocations), DefaultLimits())

	sub := subscribe(t, hub, t.Context(), actor, 0)
	hub.poll(t.Context())
	if len(sub.updates) != 1 {
		t.Fatal("expected pending version before outage")
	}
	fail = true
	hub.poll(t.Context())
	next(t, sub, 0, domain.ErrUnavailable)
	if len(hub.groups) != 0 || hub.count != 0 {
		t.Fatal("reader outage retained subscribers or owner state")
	}
}

type revocationsFunc func(context.Context, uuid.UUID) (int64, error)

func (f revocationsFunc) Cutoff(ctx context.Context, owner uuid.UUID) (int64, error) {
	return f(ctx, owner)
}

func TestPollingCancelsInFlightSessionCheckOnClose(t *testing.T) {
	actor := testkit.Actor()
	started := make(chan struct{})
	var checks atomic.Int32
	revocations := revocationsFunc(func(ctx context.Context, _ uuid.UUID) (int64, error) {
		if checks.Add(1) == 1 { // Admission.
			return 0, nil
		}
		close(started)
		<-ctx.Done()
		return 0, ctx.Err()
	})
	hub := testHub(t, versionsFunc(func(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error) {
		return map[uuid.UUID]int64{actor.UserID: 3}, nil
	}), revocations, DefaultLimits())
	sub := subscribe(t, hub, t.Context(), actor, 0)
	hub.poll(t.Context())
	result := make(chan error, 1)
	go func() {
		_, err := sub.Next(t.Context())
		result <- err
	}()
	await(t, started)
	sub.Close()
	if err := await(t, result); !errors.Is(err, context.Canceled) {
		t.Fatalf("in-flight session check was not canceled with the subscription: %v", err)
	}
}

func TestPollingRetainsPendingVersionWhenWaitIsCanceled(t *testing.T) {
	actor := testkit.Actor()
	started := make(chan struct{})
	var checks atomic.Int32
	revocations := revocationsFunc(func(ctx context.Context, _ uuid.UUID) (int64, error) {
		if checks.Add(1) == 2 {
			close(started)
			<-ctx.Done()
			return 0, ctx.Err()
		}
		return 0, nil
	})
	hub := testHub(t, versionsFunc(func(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error) {
		return map[uuid.UUID]int64{actor.UserID: 3}, nil
	}), revocations, DefaultLimits())
	sub := subscribe(t, hub, t.Context(), actor, 0)
	hub.poll(t.Context())
	wait, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	result := make(chan error, 1)
	go func() {
		_, err := sub.Next(wait)
		result <- err
	}()
	await(t, started)
	cancel()
	if err := await(t, result); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelable wait error = %v", err)
	}
	next(t, sub, 3, nil)
}

func TestSubscribeRejectsTimedOutAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name      string
		lookupErr error
	}{
		{"lookup_timeout", context.DeadlineExceeded},
		{"late_success", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				parent, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				start := time.Now()
				hub := testHub(t, nil, revocationsFunc(func(ctx context.Context, _ uuid.UUID) (int64, error) {
					if deadline, ok := ctx.Deadline(); !ok || deadline != start.Add(5*time.Second) {
						t.Fatalf("authorization deadline = %v, want 5s from start", deadline)
					}
					<-ctx.Done()
					return 0, tc.lookupErr
				}), DefaultLimits())

				sub, err := hub.Subscribe(parent, testkit.Actor(), 0)
				if sub != nil || !errors.Is(err, context.DeadlineExceeded) {
					t.Fatalf("Subscribe = %v, %v, want no subscription and deadline exceeded", sub, err)
				}
				if parent.Err() != nil || hub.count != 0 || len(hub.groups) != 0 {
					t.Fatal("authorization timeout canceled the session or consumed capacity")
				}
			})
		})
	}
}

func TestSubscribeAuthorizationDoesNotShortenSession(t *testing.T) {
	for _, lifetime := range []time.Duration{2 * time.Second, 4 * time.Minute} {
		t.Run(lifetime.String(), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				parent, cancel := context.WithTimeout(t.Context(), lifetime)
				defer cancel()
				start := time.Now()
				var authorization context.Context
				hub := testHub(t, nil, revocationsFunc(func(ctx context.Context, _ uuid.UUID) (int64, error) {
					authorization = ctx
					return 0, nil
				}), DefaultLimits())
				sub := subscribe(t, hub, parent, testkit.Actor(), 0)

				if deadline, ok := authorization.Deadline(); !ok || deadline != start.Add(min(lifetime, 5*time.Second)) {
					t.Fatalf("authorization deadline = %v, want min(session deadline, now + 5s)", deadline)
				}
				if authorization.Err() != context.Canceled || sub.Context().Err() != nil {
					t.Fatal("authorization context leaked or its cancellation closed the subscription")
				}
				if deadline, ok := sub.Context().Deadline(); !ok || deadline != start.Add(lifetime) {
					t.Fatalf("subscription deadline = %v, want parent lifetime %v", deadline, lifetime)
				}
				if lifetime > 5*time.Second {
					<-time.After(5 * time.Second) // Advances only the synctest clock.
					if sub.Context().Err() != nil {
						t.Fatal("subscription did not outlive its authorization deadline")
					}
				}
				cancel()
				synctest.Wait()
				if sub.Context().Err() != context.Canceled || hub.count != 0 || len(hub.groups) != 0 {
					t.Fatal("session cancellation did not release the subscription and slot")
				}
			})
		})
	}
}

func TestSubscribeRejectsCanceledAuthorization(t *testing.T) {
	parent, cancel := context.WithCancel(t.Context())
	defer cancel()
	hub := testHub(t, nil, revocationsFunc(func(context.Context, uuid.UUID) (int64, error) {
		cancel()
		return 0, nil
	}), DefaultLimits())
	sub, err := hub.Subscribe(parent, testkit.Actor(), 0)
	if sub != nil || !errors.Is(err, context.Canceled) || hub.count != 0 {
		t.Fatalf("canceled admission = %v, %v, occupied slots = %d", sub, err, hub.count)
	}
}
