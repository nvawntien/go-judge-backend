package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

// Synthetic durable consumer: no real event inventory. One locked atomic file
// commits effect and identity together. Recreating the object models restart.
type syntheticConsumer struct{ dir, selected string }

func (c syntheticConsumer) apply(v Record) error {
	if v.Input.Lane != c.selected {
		return nil
	} // Unsupported versions must not consume identity.
	lock, e := os.OpenFile(filepath.Join(c.dir, "lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return e
	}
	defer lock.Close()
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); e != nil {
		return e
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	seen := map[string]int{}
	b, e := os.ReadFile(filepath.Join(c.dir, "effects"))
	if e == nil {
		if e = json.Unmarshal(b, &seen); e != nil {
			return e
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	key := v.Fact.Source + "/" + v.Fact.EventID
	if seen[key] != 0 {
		return nil
	}
	seen[key] = 1
	b, e = json.Marshal(seen)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(c.dir, "commit-")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	if e = os.Rename(name, filepath.Join(c.dir, "effects")); e != nil {
		return e
	}
	d, e := os.Open(c.dir)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func TestDurableSyntheticConsumerRestartAndConcurrency(t *testing.T) {
	r := registry(t, "v")
	p := batch(t, r, "42", "v1", "v2")
	v := p.Records()
	dir := t.TempDir()
	c := syntheticConsumer{dir, "v1"}
	if e := c.apply(v[1]); e != nil {
		t.Fatal(e)
	}
	if _, e := os.Stat(filepath.Join(dir, "effects")); !os.IsNotExist(e) {
		t.Fatal("unsupported version consumed identity")
	}
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- c.apply(v[0]) }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	restarted := syntheticConsumer{dir, "v2"}
	if e := restarted.apply(v[1]); e != nil {
		t.Fatal(e)
	}
	fresh := batch(t, r, "42", "v2")
	if e := restarted.apply(fresh.Records()[0]); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(dir, "effects"))
	if e != nil {
		t.Fatal(e)
	}
	var counts map[string]int
	if json.Unmarshal(b, &counts) != nil || len(counts) != 2 {
		t.Fatal("effects lost or repeated")
	}
	for _, n := range counts {
		if n != 1 {
			t.Fatal("effect repeated")
		}
	}
}

func TestDualPublicationDurableEffect(t *testing.T) {
	m := newModel(registry(t, "v"))
	m.enqueue(batch(t, m.r, "42", "v1", "v2"))
	dir := t.TempDir()
	consumer := syntheticConsumer{dir, "v1"}
	var mu sync.Mutex
	first := true
	m.ackFailure = true
	s := senderFunc(func(_ context.Context, p Publication) (Result, error) {
		v := p.Record()
		mu.Lock()
		defer mu.Unlock()
		if v.Input.Lane == "v2" && first {
			first = false
			return Result{Outcome: Retryable}, nil
		}
		if e := consumer.apply(v); e != nil {
			return Result{}, e
		}
		return Result{Outcome: Acknowledged}, nil
	})
	if e := runner(t, m, s, 2).Once(context.Background()); !errors.Is(e, ErrStorage) {
		t.Fatal("missing ack/status split", e)
	}
	consumer = syntheticConsumer{dir, "v2"}
	m.mu.Lock()
	m.now = m.now.Add(3 * time.Minute)
	m.mu.Unlock()
	if e := runner(t, m, s, 2).Once(context.Background()); e != nil {
		t.Fatal(e)
	}
	b, e := os.ReadFile(filepath.Join(dir, "effects"))
	if e != nil {
		t.Fatal(e)
	}
	var effects map[string]int
	if json.Unmarshal(b, &effects) != nil || len(effects) != 1 {
		t.Fatal("durable effect repeated or lost")
	}
	for _, n := range effects {
		if n != 1 {
			t.Fatal("effect repeated")
		}
	}
}

func TestDelayedSenderAfterLeaseRecovery(t *testing.T) {
	m := newModel(registry(t, "v"))
	m.enqueue(batch(t, m.r, "42", "v1"))
	m.enqueue(batch(t, m.r, "42", "v1"))
	c := syntheticConsumer{t.TempDir(), "v1"}
	started, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	slow := runner(t, m, senderFunc(func(_ context.Context, p Publication) (Result, error) {
		close(started)
		<-release
		if e := c.apply(p.Record()); e != nil {
			return Result{}, e
		}
		return Result{Outcome: Acknowledged}, nil
	}), 1)
	go func() { done <- slow.Once(context.Background()) }()
	<-started
	m.mu.Lock()
	m.now = m.now.Add(3 * time.Minute)
	m.mu.Unlock()
	var firstSequences []int64
	fast := runner(t, m, senderFunc(func(_ context.Context, p Publication) (Result, error) {
		firstSequences = append(firstSequences, p.Record().Sequence)
		if e := c.apply(p.Record()); e != nil {
			return Result{}, e
		}
		return Result{Outcome: Acknowledged}, nil
	}), 1)
	if e := fast.Once(context.Background()); e != nil {
		t.Fatal(e)
	}
	if e := fast.Once(context.Background()); e != nil {
		t.Fatal(e)
	}
	close(release)
	if e := <-done; !errors.Is(e, ErrOwnership) {
		t.Fatal("stale sender advanced state", e)
	}
	if len(firstSequences) != 2 || firstSequences[0] != 1 || firstSequences[1] != 2 {
		t.Fatal("first-progress order", firstSequences)
	}
	b, e := os.ReadFile(filepath.Join(c.dir, "effects"))
	if e != nil {
		t.Fatal(e)
	}
	var effects map[string]int
	if json.Unmarshal(b, &effects) != nil || len(effects) != 2 {
		t.Fatal("late duplicate repeated durable effect")
	}
}
