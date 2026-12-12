package outbox

import (
	"context"
	"errors"
	"math/rand/v2"
	"sync"
	"time"
)

type Claim struct {
	ID, Token  string
	Generation int64
	RetrySteps int
}
type Ack struct {
	Partition int32
	Offset    int64
}
type Outcome string

const (
	Acknowledged Outcome = "acknowledged"
	Retryable    Outcome = "retryable"
	Uncertain    Outcome = "uncertain"
	Quarantined  Outcome = "quarantined"
)

const Deferred Outcome = "deferred"

type Result struct {
	Outcome Outcome
	Ack     Ack
}
type Store interface {
	ClaimHeads(context.Context, int, string, time.Duration) ([]Claim, error)
	Preflight(context.Context, Claim, time.Duration) (Publication, error)
	Renew(context.Context, Claim, time.Duration) error
	Complete(context.Context, Claim, Ack) error
	Retry(context.Context, Claim, time.Duration, Outcome) error
	Release(context.Context, Claim) error
	Quarantine(context.Context, Claim) error
}

// Send must return only after its bounded work is reaped; otherwise ErrUnhealthy stops admission.
type Sender interface {
	Send(context.Context, Publication) (Result, error)
}
type Clock interface {
	After(time.Duration) <-chan time.Time
}
type WallClock struct{}

func (WallClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

type Policy struct {
	Capacity                                             int
	Lease, RenewEvery, SendTimeout, CleanupTimeout, Poll time.Duration
	Jitter                                               func() float64
}

func DefaultPolicy() Policy {
	return Policy{4, 120 * time.Second, 30 * time.Second, 30 * time.Second, 5 * time.Second, 2 * time.Second, func() float64 { return .8 + .4*rand.Float64() }}
}
func (p Policy) Validate() error {
	if p.Capacity < 1 || p.Capacity > 100 || p.SendTimeout <= 0 || p.CleanupTimeout <= 0 || p.Poll <= 0 || p.RenewEvery <= 0 || p.Lease <= p.SendTimeout+p.CleanupTimeout || p.RenewEvery >= p.Lease/2 || p.Jitter == nil {
		return ErrInvalid
	}
	return nil
}
func (p Policy) Backoff(failures int) time.Duration {
	d := 2 * time.Second
	for i := 0; i < failures && d < 60*time.Second; i++ {
		d *= 2
	}
	j := p.Jitter()
	if j < .8 {
		j = .8
	}
	if j > 1.2 {
		j = 1.2
	}
	if !(j >= .8 && j <= 1.2) {
		j = 1
	}
	d = time.Duration(float64(d) * j)
	if d > 60*time.Second {
		d = 60 * time.Second
	}
	return d
}

type Runner struct {
	store     Store
	sender    Sender
	clock     Clock
	policy    Policy
	owner     string
	slots     chan struct{}
	mu        sync.Mutex
	unhealthy bool
	running   bool
}

func NewRunner(s Store, sender Sender, clock Clock, p Policy, owner string) (*Runner, error) {
	if p.Validate() != nil || s == nil || sender == nil || clock == nil || !text(owner) {
		return nil, ErrInvalid
	}
	if c, ok := sender.(interface{ Capacity() int }); ok && c.Capacity() != p.Capacity {
		return nil, ErrInvalid
	}
	if b, ok := sender.(interface {
		Bounds() (time.Duration, time.Duration)
	}); ok {
		send, cleanup := b.Bounds()
		if send > p.SendTimeout || cleanup > p.CleanupTimeout {
			return nil, ErrInvalid
		}
	}
	if b, ok := sender.(interface{ bindRunner() error }); ok {
		if e := b.bindRunner(); e != nil {
			return nil, e
		}
	}
	return &Runner{store: s, sender: sender, clock: clock, policy: p, owner: owner, slots: make(chan struct{}, p.Capacity)}, nil
}

// Run gives each bounded slot independent progress. Only idle/error paths poll.
func (r *Runner) Run(ctx context.Context) error {
	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return ErrInvalid
	}
	r.running = true
	r.mu.Unlock()
	defer func() { r.mu.Lock(); r.running = false; r.mu.Unlock() }()
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	failures := make(chan error, r.policy.Capacity)
	var workers sync.WaitGroup
	for i := 0; i < r.policy.Capacity; i++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for {
				worked, err := r.once(child, 1)
				if errors.Is(err, ErrUnhealthy) || errors.Is(err, ErrInvalid) || errors.Is(err, ErrMapping) {
					failures <- err
					cancel()
					return
				}
				if child.Err() != nil {
					return
				}
				if worked && err == nil {
					continue
				}
				select {
				case <-child.Done():
					return
				case <-r.clock.After(r.policy.Poll):
				}
			}
		}()
	}
	workers.Wait()
	select {
	case e := <-failures:
		return e
	default:
		return ctx.Err()
	}
}
func (r *Runner) Once(ctx context.Context) error {
	_, err := r.once(ctx, r.policy.Capacity)
	return err
}

// once is bounded finite work for tests/adapters. Run uses one record per worker.
func (r *Runner) once(ctx context.Context, limit int) (bool, error) {

	r.mu.Lock()
	bad := r.unhealthy
	r.mu.Unlock()
	if bad {
		return false, ErrUnhealthy
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	n := 0
reserve:
	for n < limit {
		select {
		case r.slots <- struct{}{}:
			n++
		default:
			break reserve
		}
	}
	if n == 0 {
		return false, nil
	}
	claims, err := r.store.ClaimHeads(ctx, n, r.owner, r.policy.Lease)
	if len(claims) > n {
		err = ErrInvalid
		claims = nil
	}
	if err != nil {
		for i := 0; i < n; i++ {
			<-r.slots
		}
		return false, err
	}
	for i := len(claims); i < n; i++ {
		<-r.slots
	}
	var wg sync.WaitGroup
	errs := make(chan error, len(claims))
	for _, c := range claims {
		wg.Add(1)
		go func(c Claim) {
			defer wg.Done()
			defer func() { <-r.slots }()
			if e := r.deliver(ctx, c); e != nil {
				errs <- e
			}
		}(c)
	}
	wg.Wait()
	close(errs)
	return len(claims) > 0, errors.Join(readErrors(errs)...)
}
func readErrors(ch <-chan error) []error {
	var es []error
	for e := range ch {
		es = append(es, e)
	}
	return es
}
func (r *Runner) cleanup(c Claim, fn func(context.Context, Claim) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), r.policy.CleanupTimeout)
	defer cancel()
	return fn(ctx, c)
}
func (r *Runner) deliver(ctx context.Context, c Claim) error {
	r.mu.Lock()
	bad := r.unhealthy
	r.mu.Unlock()
	if bad {
		_ = r.cleanup(c, r.store.Release)
		return ErrUnhealthy
	}
	pub, e := r.store.Preflight(ctx, c, r.policy.SendTimeout+r.policy.CleanupTimeout)
	if e != nil {
		if errors.Is(e, ErrInvalid) {
			return r.cleanup(c, r.store.Quarantine)
		}
		_ = r.cleanup(c, r.store.Release)
		return e
	}
	child, cancel := context.WithTimeout(ctx, r.policy.SendTimeout)
	defer cancel()
	stopped := make(chan struct{})
	renewed := make(chan struct{})
	go func() {
		defer close(renewed)
		for {
			select {
			case <-stopped:
				return
			case <-child.Done():
				return
			case <-r.clock.After(r.policy.RenewEvery):
				if r.store.Renew(child, c, r.policy.Lease) != nil {
					cancel()
					return
				}
			}
		}
	}()
	result, e := r.sender.Send(child, pub)
	close(stopped)
	cancel()
	<-renewed
	if errors.Is(e, ErrUnhealthy) {
		r.mu.Lock()
		r.unhealthy = true
		r.mu.Unlock()
		return e
	}
	// After preflight, even a no-start report cannot erase a durable dispatch reservation.
	// Conservatively resolve it as uncertain; Release is only for undispatched claims.
	if e != nil || result.Outcome == Uncertain {
		return r.cleanup(c, func(x context.Context, c Claim) error {
			return r.store.Retry(x, c, r.policy.Backoff(c.RetrySteps), Uncertain)
		})
	}
	switch result.Outcome {
	case Acknowledged:
		return r.cleanup(c, func(x context.Context, c Claim) error { return r.store.Complete(x, c, result.Ack) })
	case Deferred:
		return r.cleanup(c, func(x context.Context, c Claim) error {
			return r.store.Retry(x, c, r.policy.Backoff(c.RetrySteps), Uncertain)
		})
	case Retryable:
		return r.cleanup(c, func(x context.Context, c Claim) error {
			return r.store.Retry(x, c, r.policy.Backoff(c.RetrySteps), Retryable)
		})
	case Quarantined:
		return r.cleanup(c, func(x context.Context, c Claim) error {
			return r.store.Retry(x, c, r.policy.Backoff(c.RetrySteps), Uncertain)
		})
	default:
		return ErrInvalid
	}
}
