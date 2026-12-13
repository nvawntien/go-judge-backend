package stream

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
)

const subscribeAuthorizationTimeout = 5 * time.Second

var _ outbound.StreamSubscriber = (*Hub)(nil)

type VersionReader interface {
	Versions(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error)
}

type Limits struct {
	Interval    time.Duration
	Connections int
	PerOwner    int
	Workers     int
	BatchSize   int
}

func DefaultLimits() Limits {
	return Limits{Interval: 2 * time.Second, Connections: 100, PerOwner: 3, Workers: 4, BatchSize: 100}
}

// Hub polls owner versions once per cycle. The caller owns the lifetime of Run.
type Hub struct {
	reader      VersionReader
	clock       outbound.Clock
	revocations auth.Revocations
	limits      Limits

	mu      sync.Mutex
	groups  map[uuid.UUID]*ownerGroup
	count   int
	started bool
	closed  bool
}

type ownerGroup struct {
	subs  map[*Subscription]struct{}
	batch *pollBatch
}

// pollBatch is shared by groups in one in-flight query. The final group to
// leave cancels the query; closing one group does not disrupt other owners.
type pollBatch struct {
	remaining int
	cancel    context.CancelFunc
}

func NewHub(reader VersionReader, clock outbound.Clock, revocations auth.Revocations, limits Limits) (*Hub, error) {
	maximum := DefaultLimits()
	if limits.Interval <= 0 || limits.Connections < 1 || limits.Connections > maximum.Connections ||
		limits.PerOwner < 1 || limits.PerOwner > min(limits.Connections, maximum.PerOwner) ||
		limits.Workers < 1 || limits.Workers > maximum.Workers ||
		limits.BatchSize < 1 || limits.BatchSize > maximum.BatchSize {
		return nil, domain.ErrUnapproved
	}
	return &Hub{
		reader: reader, clock: clock, revocations: revocations, limits: limits,
		groups: make(map[uuid.UUID]*ownerGroup),
	}, nil
}

// Subscription carries only versions. It never shares unread counts or authorization
// results with another subscriber, even when their UUIDs match.
type Subscription struct {
	hub     *Hub
	group   *ownerGroup
	ctx     context.Context
	cancel  context.CancelCauseFunc
	actor   auth.Actor
	updates chan int64
	done    chan struct{}

	// Written under hub.mu. terminal is read after done closes.
	last     int64
	stop     func() bool
	terminal error
}

// Subscribe starts after the subscriber's own authoritative snapshot. Comparing
// every poll to this cursor also catches commits between snapshot and registration.
func (h *Hub) Subscribe(ctx context.Context, actor auth.Actor, after int64) (outbound.StreamSubscription, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Bound the lookup without shortening the subscription's lifetime.
	checkCtx, stopCheck := context.WithTimeout(ctx, subscribeAuthorizationTimeout)
	checkErr := actor.Check(checkCtx, h.clock.Now(), h.revocations)
	ctxErr := checkCtx.Err()
	stopCheck()
	if ctxErr != nil {
		return nil, ctxErr
	}
	if checkErr != nil {
		return nil, checkErr
	}

	h.mu.Lock()
	defer h.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if h.closed {
		return nil, domain.ErrUnavailable
	}
	group := h.groups[actor.UserID]
	if h.count >= h.limits.Connections || (group != nil && len(group.subs) >= h.limits.PerOwner) {
		return nil, outbound.ErrStreamCapacity
	}
	if group == nil {
		group = &ownerGroup{subs: make(map[*Subscription]struct{})}
		h.groups[actor.UserID] = group
	}
	activeCtx, cancel := context.WithCancelCause(ctx)
	sub := &Subscription{
		hub: h, group: group, ctx: activeCtx, cancel: cancel, actor: actor, last: after,
		updates: make(chan int64, 1), done: make(chan struct{}),
	}
	group.subs[sub] = struct{}{}
	h.count++
	sub.stop = context.AfterFunc(ctx, func() { sub.finish(ctx.Err()) })
	return sub, nil
}

// Context ends when the subscription relinquishes its slot and carries the cause.
func (s *Subscription) Context() context.Context { return s.ctx }

// Next returns a newer committed owner version after checking this session again.
// The caller still owns authorization at the instant it writes a stream frame.
func (s *Subscription) Next(ctx context.Context) (int64, error) {
	if err := s.stopped(); err != nil {
		return 0, err
	}
	select {
	case <-ctx.Done():
		return 0, ctx.Err()
	case <-s.ctx.Done():
		return 0, s.stopped()
	case <-s.done:
		return 0, s.terminal
	case version := <-s.updates:
		return s.authorizeNext(ctx, version)
	}
}

func (s *Subscription) authorizeNext(ctx context.Context, version int64) (int64, error) {
	if err := s.stopped(); err != nil {
		return 0, err
	}

	checkCtx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(s.ctx, cancel)
	defer cancel()
	defer stop()
	err := s.actor.Check(checkCtx, s.hub.clock.Now(), s.hub.revocations)
	if stopped := s.stopped(); stopped != nil {
		return 0, stopped
	}
	if canceled := ctx.Err(); canceled != nil {
		// A canceled wait must not consume the latest version for a still-active session.
		s.hub.mu.Lock()
		if _, active := s.group.subs[s]; active && s.last == version {
			select {
			case s.updates <- version:
			default:
			}
		}
		s.hub.mu.Unlock()
		return 0, canceled
	}
	if err != nil {
		s.finish(err)
		return 0, err
	}
	return version, nil
}

func (s *Subscription) stopped() error {
	select {
	case <-s.done:
		return s.terminal
	default:
		return s.ctx.Err()
	}
}

func (s *Subscription) Close() {
	s.finish(context.Canceled)
}

func (s *Subscription) finish(err error) {
	s.hub.mu.Lock()
	defer s.hub.mu.Unlock()
	s.hub.finishLocked(s, err)
}

func (h *Hub) finishLocked(sub *Subscription, err error) {
	group := sub.group
	if _, active := group.subs[sub]; !active {
		return
	}
	sub.stop()
	delete(group.subs, sub)
	h.count--
	sub.terminal = err
	close(sub.done)
	sub.cancel(err)
	if len(group.subs) == 0 {
		delete(h.groups, sub.actor.UserID)
		if group.batch != nil {
			group.batch.remaining--
			if group.batch.remaining == 0 {
				group.batch.cancel()
			}
		}
	}
}

// Run stops scheduling polls on cancellation and joins the in-flight readers.
func (h *Hub) Run(ctx context.Context) error {
	ticker := time.NewTicker(h.limits.Interval)
	defer ticker.Stop()
	return h.run(ctx, ticker.C)
}

func (h *Hub) run(ctx context.Context, ticks <-chan time.Time) error {
	h.mu.Lock()
	if h.started {
		h.mu.Unlock()
		return domain.ErrConflict
	}
	h.started = true
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.closed = true
		for _, group := range h.groups {
			for sub := range group.subs {
				h.finishLocked(sub, context.Canceled)
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case _, ok := <-ticks:
			if !ok {
				return nil
			}
			h.poll(ctx)
		}
	}
}

type pollTarget struct {
	owner uuid.UUID
	group *ownerGroup
}

func (h *Hub) poll(ctx context.Context) {
	h.mu.Lock()
	targets := make([]pollTarget, 0, len(h.groups))
	for owner, group := range h.groups {
		targets = append(targets, pollTarget{owner: owner, group: group})
	}
	h.mu.Unlock()

	batchSize := h.limits.BatchSize
	workers := min(h.limits.Workers, (len(targets)+batchSize-1)/batchSize)
	var reads sync.WaitGroup
	for worker := range workers {
		reads.Go(func() {
			for start := worker * batchSize; start < len(targets) && ctx.Err() == nil; start += workers * batchSize {
				h.readBatch(ctx, targets[start:min(start+batchSize, len(targets))])
			}
		})
	}
	reads.Wait()
}

func (h *Hub) readBatch(ctx context.Context, candidates []pollTarget) {
	readCtx, cancel := context.WithTimeout(ctx, h.limits.Interval)
	defer cancel()
	batch := &pollBatch{cancel: cancel}
	targets := make([]pollTarget, 0, len(candidates))
	owners := make([]uuid.UUID, 0, len(candidates))
	h.mu.Lock()
	for _, target := range candidates {
		// A new group for the same owner must never receive an old group's result.
		if h.groups[target.owner] != target.group {
			continue
		}
		target.group.batch = batch
		batch.remaining++
		targets = append(targets, target)
		owners = append(owners, target.owner)
	}
	h.mu.Unlock()
	if len(owners) == 0 {
		return
	}

	versions, err := h.reader.Versions(readCtx, owners)
	if err == nil {
		err = readCtx.Err()
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, target := range targets {
		target.group.batch = nil
		if ctx.Err() != nil || h.groups[target.owner] != target.group {
			continue
		}
		for sub := range target.group.subs {
			if err != nil {
				h.finishLocked(sub, domain.ErrUnavailable)
				continue
			}
			sub.offerLocked(versions[target.owner])
		}
	}
}

func (s *Subscription) offerLocked(version int64) {
	if version <= s.last {
		return
	}
	s.last = version
	select {
	case s.updates <- version:
	default:
		select {
		case <-s.updates:
		default:
		}
		s.updates <- version
	}
}
