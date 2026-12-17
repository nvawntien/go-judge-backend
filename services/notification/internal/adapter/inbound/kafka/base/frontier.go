package base

import (
	"errors"
	"math"
	"sync"
)

type observed struct {
	offset  int64
	durable bool
}

// Frontier is one topic/partition claim. Mark belongs to its authenticated broker session.
// Revoke serializes with synchronous Mark; callers cancel/join work before releasing the session.
type Frontier struct {
	mu         sync.Mutex
	generation int64
	live       bool
	bound      int
	rows       []observed
	last, next int64
}

func NewFrontier(generation int64, bound int) *Frontier {
	return &Frontier{generation: generation, live: true, bound: bound, last: -1, next: -1}
}
func (f *Frontier) Observe(generation, offset int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.live || generation != f.generation {
		return errors.New("stale partition generation")
	}
	if offset < 0 || offset == math.MaxInt64 || offset <= f.last || f.bound <= 0 || len(f.rows) >= f.bound {
		return errors.New("invalid or over-capacity observed offset")
	}
	f.rows = append(f.rows, observed{offset: offset})
	f.last = offset
	return nil
}

// Durable must only follow successful owning transaction commit, including sanitized dispositions.
func (f *Frontier) Durable(generation, offset int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.live || generation != f.generation {
		return errors.New("stale partition generation")
	}
	found := false
	for i := range f.rows {
		if f.rows[i].offset == offset {
			f.rows[i].durable = true
			found = true
			break
		}
	}
	if !found {
		return errors.New("unobserved offset")
	}
	for len(f.rows) > 0 && f.rows[0].durable {
		f.next = f.rows[0].offset + 1
		f.rows = f.rows[1:]
	}
	return nil
}
func (f *Frontier) Acknowledge(generation int64, mark func(int64)) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.live || generation != f.generation {
		return errors.New("stale partition generation")
	}
	if f.next >= 0 {
		mark(f.next)
	}
	return nil
}
func (f *Frontier) Revoke(generation int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if generation == f.generation {
		f.live = false
	}
}
