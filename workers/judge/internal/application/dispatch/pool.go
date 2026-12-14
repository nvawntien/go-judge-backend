// Package dispatch shares the worker's non-preemptive job budget between
// official jobs, practice and Run Code. Each Kafka claim waits for one slot.
package dispatch

import (
	"container/list"
	"context"
	"sync"
)

type Pool struct {
	mu               sync.Mutex
	free, burst      int
	normal, official list.List
}

func New(size int) *Pool {
	if size < 1 {
		panic("worker capacity must be positive")
	}
	return &Pool{free: size}
}

// Acquire queues FIFO within each lane. Cancellation racing a grant returns
// the granted slot before leaving, including during Kafka rebalances.
func (p *Pool) Acquire(ctx context.Context, official bool) bool {
	if ctx.Err() != nil {
		return false
	}
	ready := make(chan struct{})
	p.mu.Lock()
	q := &p.normal
	if official {
		q = &p.official
	}
	item := q.PushBack(ready)
	p.dispatch()
	p.mu.Unlock()
	select {
	case <-ready:
		return true
	case <-ctx.Done():
		p.mu.Lock()
		select {
		case <-ready:
			p.free++
		default:
			q.Remove(item)
		}
		p.dispatch()
		p.mu.Unlock()
		return false
	}
}

func (p *Pool) Release() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.free++
	p.dispatch()
}

func (p *Pool) dispatch() {
	for p.free > 0 && (p.normal.Len() > 0 || p.official.Len() > 0) {
		q := &p.normal
		if p.official.Len() > 0 && (p.normal.Len() == 0 || p.burst < 3) {
			q = &p.official
			if p.normal.Len() > 0 {
				p.burst++
			} else {
				p.burst = 0
			}
		} else {
			p.burst = 0
		}
		p.free--
		close(q.Remove(q.Front()).(chan struct{}))
	}
}
