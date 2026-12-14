package dispatch

import (
	"context"
	"testing"
	"time"
)

func TestBoundedNormalProgressAndBorrowing(t *testing.T) {
	p := New(1)
	if !p.Acquire(t.Context(), false) {
		t.Fatal("initial slot")
	}
	// Queue two full cycles behind a running normal job.
	var waits []chan struct{}
	for i := range 8 {
		ready := make(chan struct{})
		if i%4 == 3 {
			p.normal.PushBack(ready)
		} else {
			p.official.PushBack(ready)
		}
		waits = append(waits, ready)
	}
	for i, ready := range waits {
		p.Release()
		select {
		case <-ready:
		default:
			t.Fatalf("grant %d out of order", i)
		}
		if p.free != 0 {
			t.Fatal("overcommitted")
		}
	}
	p.Release()
	for _, official := range []bool{false, false, true, true} {
		if !p.Acquire(t.Context(), official) {
			t.Fatal("idle capacity unavailable")
		}
		p.Release()
	}
}

func TestCancellationRetainsCapacity(t *testing.T) {
	p := New(1)
	p.Acquire(t.Context(), true)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Millisecond)
	defer cancel()
	if p.Acquire(ctx, false) {
		t.Fatal("exceeded capacity")
	}
	p.Release()
	if p.free != 1 || p.normal.Len() != 0 {
		t.Fatal("lost capacity after cancellation")
	}
}
