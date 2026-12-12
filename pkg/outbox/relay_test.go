package outbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func registry(t *testing.T, version string) *Registry {
	t.Helper()
	ms := []Mapping{}
	for _, name := range []string{"item-recorded.v1", "item-updated.v1", "item-recorded.v2"} {
		lane, cohort := "v1", "first"
		if name == "item-recorded.v2" {
			lane, cohort = "v2", "second"
		}
		ms = append(ms, Mapping{KeyFormat: OpaqueKey, Producer: "synthetic", Kind: "item", Type: "astracode.synthetic." + name, Source: "astracode/synthetic-service", Destination: "synthetic.events", Lane: lane, Cohort: cohort, ValidateData: func(v json.RawMessage) error {
			var x struct {
				Value *int `json:"value"`
			}
			if json.Unmarshal(v, &x) != nil || x.Value == nil {
				return ErrInvalid
			}
			return nil
		}})
	}
	r, e := NewRegistry(version, ms)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func batch(t *testing.T, r *Registry, key string, versions ...string) Prepared {
	t.Helper()
	f := Fact{ID: uuid.NewString(), EventID: uuid.NewString(), Producer: "synthetic", Kind: "item", AggregateKey: key, Source: "astracode/synthetic-service", Time: time.Date(2026, 12, 6, 1, 2, 3, 123456789, time.UTC)}
	var in []Input
	for _, v := range versions {
		typ := "astracode.synthetic.item-recorded." + v
		raw := fmt.Sprintf(`{"specversion":"1.0","id":%q,"source":%q,"subject":%q,"type":%q,"time":%q,"datacontenttype":"application/json","data":{"value":1}}`, f.EventID, f.Source, key, typ, f.Time.Format(time.RFC3339Nano))
		in = append(in, Input{ID: uuid.NewString(), Type: typ, Destination: "synthetic.events", Key: key, Lane: v, Payload: []byte(raw)})
	}
	p, e := r.Prepare(f, in)
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestRegistryIntegrity(t *testing.T) {
	r := registry(t, "reviewed-1")
	p := batch(t, r, "42", "v1", "v2")
	rs := p.Records()
	original := bytes.Clone(rs[0].Input.Payload)
	rs[0].Input.Payload[0] = '!'
	if !bytes.Equal(p.Records()[0].Input.Payload, original) {
		t.Fatal("mutable payload escaped")
	}
	for _, mutate := range []func(*Fact, *[]Input){
		func(f *Fact, v *[]Input) { (*v)[0].Lane = "new-free-lane" }, func(f *Fact, v *[]Input) { (*v)[0].Key = "another-aggregate" }, func(f *Fact, v *[]Input) { f.Source = "wrong" }, func(f *Fact, v *[]Input) { (*v)[0].Destination = "unreviewed" },
		func(f *Fact, v *[]Input) { dup := (*v)[0]; dup.ID = uuid.NewString(); *v = append(*v, dup) }, func(f *Fact, v *[]Input) { (*v)[0].Payload = []byte(`{"id":"duplicate","id":"ambiguous"}`) }, func(f *Fact, v *[]Input) { (*v)[0].Payload = bytes.Repeat([]byte(" "), 65537) },
	} {
		v := p.Records()
		f := v[0].Fact
		inputs := []Input{v[0].Input, v[1].Input}
		mutate(&f, &inputs)
		if _, e := r.Prepare(f, inputs); e == nil {
			t.Fatal("conflict accepted")
		}
	}
	_, e := NewRegistry("v", []Mapping{{Producer: "p", Kind: "k", Type: "a", Destination: "d", Lane: "one", Cohort: "c", Legacy: true}, {Producer: "p", Kind: "k", Type: "b", Destination: "d", Lane: "two", Cohort: "c", Legacy: true}})
	if !errors.Is(e, ErrMapping) {
		t.Fatal(e)
	}
}
func TestPolicyFakeClockBackoff(t *testing.T) {
	p := DefaultPolicy()
	for _, j := range []float64{.1, .8, 1, 1.2, 9} {
		p.Jitter = func() float64 { return j }
		for _, n := range []int{0, 1, 5, 1000000} {
			d := p.Backoff(n)
			if d < 1600*time.Millisecond || d > 60*time.Second {
				t.Fatal(d)
			}
		}
	}
	p.Lease = p.SendTimeout
	if p.Validate() == nil {
		t.Fatal("unsafe timing accepted")
	}
}

// modelStore is a synthetic port model, not PostgreSQL/concurrency evidence.
type modelRow struct {
	record               Record
	state                string
	gen                  int64
	token                string
	expiry, due          time.Time
	failures, retries    int
	dispatched, resolved int64
	uncertain            int
}
type modelStore struct {
	mu         sync.Mutex
	r          *Registry
	now        time.Time
	rows       []*modelRow
	seq        map[string]int64
	claims     int
	ackFailure bool
	expired    bool
}

func newModel(r *Registry) *modelStore {
	return &modelStore{r: r, now: time.Now().UTC(), seq: map[string]int64{}}
}
func (m *modelStore) enqueue(p Prepared) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := p.Records()[0].Fact.AggregateKey
	m.seq[key]++
	for _, r := range p.Records() {
		r.Sequence = m.seq[key]
		m.rows = append(m.rows, &modelRow{record: r, state: "PENDING", dispatched: -1, resolved: -1})
	}
}
func (m *modelStore) ClaimHeads(ctx context.Context, n int, _ string, lease time.Duration) ([]Claim, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.claims++
	var out []Claim
	for _, v := range m.rows {
		if len(out) == n {
			break
		}
		if v.state == "PUBLISHED" || v.state == "FAILED" || v.due.After(m.now) || (v.state == "CLAIMED" && v.expiry.After(m.now)) {
			continue
		}
		blocked := false
		for _, w := range m.rows {
			if w.record.Fact.AggregateKey == v.record.Fact.AggregateKey && w.record.Input.Lane == v.record.Input.Lane && w.record.Sequence < v.record.Sequence && w.state != "PUBLISHED" {
				blocked = true
			}
		}
		if blocked {
			continue
		}
		if v.state == "CLAIMED" && v.dispatched == v.gen && v.resolved != v.gen {
			v.uncertain++
			v.resolved = v.gen
		}
		v.gen++
		v.token = uuid.NewString()
		v.state = "CLAIMED"
		v.expiry = m.now.Add(lease)
		out = append(out, Claim{v.record.Input.ID, v.token, v.gen, v.retries})
	}
	return out, nil
}
func (m *modelStore) row(c Claim) (*modelRow, error) {
	for _, v := range m.rows {
		if v.record.Input.ID == c.ID && v.state == "CLAIMED" && v.gen == c.Generation && v.token == c.Token && v.expiry.After(m.now) {
			return v, nil
		}
	}
	return nil, ErrOwnership
}
func (m *modelStore) Preflight(_ context.Context, c Claim, margin time.Duration) (Publication, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, e := m.row(c)
	if e != nil {
		return Publication{}, e
	}
	if m.expired || !v.expiry.After(m.now.Add(margin)) {
		return Publication{}, ErrOwnership
	}
	if v.dispatched == v.gen || v.resolved == v.gen {
		return Publication{}, ErrOwnership
	}
	pub, e := m.r.FromRecord(v.record)
	if e == nil {
		v.dispatched = v.gen
	}
	return pub, e
}
func (m *modelStore) Renew(_ context.Context, c Claim, d time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, e := m.row(c)
	if e == nil {
		v.expiry = m.now.Add(d)
	}
	return e
}
func (m *modelStore) Complete(_ context.Context, c Claim, ack Ack) error {
	if ack.Partition < 0 || ack.Offset < 0 {
		return ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ackFailure {
		m.ackFailure = false
		return ErrStorage
	}
	v, e := m.row(c)
	if e == nil {
		if v.dispatched != v.gen || v.resolved == v.gen {
			return ErrOwnership
		}
		v.resolved = v.gen
		v.state = "PUBLISHED"
	}
	return e
}
func (m *modelStore) Retry(_ context.Context, c Claim, d time.Duration, o Outcome) error {
	if d < 0 || (o != Retryable && o != Uncertain && o != Deferred) {
		return ErrInvalid
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	v, e := m.row(c)
	if e == nil {
		if (o == Deferred && v.dispatched == v.gen) || (o != Deferred && v.dispatched != v.gen) || v.resolved == v.gen {
			return ErrOwnership
		}
		v.resolved = v.gen
		if o == Uncertain {
			v.uncertain++
		}
		v.state = "RETRY_WAIT"
		v.retries++
		v.due = m.now.Add(d)
		if o == Retryable {
			v.failures++
		}
	}
	return e
}
func (m *modelStore) Release(_ context.Context, c Claim) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, e := m.row(c)
	if e == nil {
		if v.dispatched == v.gen || v.resolved == v.gen {
			return ErrOwnership
		}
		v.state = "PENDING"
	}
	return e
}
func (m *modelStore) Quarantine(_ context.Context, c Claim) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, e := m.row(c)
	if e == nil {
		if v.dispatched == v.gen || v.resolved == v.gen {
			return ErrOwnership
		}
		v.state = "FAILED"
	}
	return e
}

type neverClock struct{}

func (neverClock) After(time.Duration) <-chan time.Time { return make(chan time.Time) }

type senderFunc func(context.Context, Publication) (Result, error)

func (f senderFunc) Send(c context.Context, p Publication) (Result, error) { return f(c, p) }
func runner(t *testing.T, m *modelStore, s Sender, cap int) *Runner {
	p := DefaultPolicy()
	p.Capacity = cap
	r, e := NewRunner(m, s, neverClock{}, p, "isolated")
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func TestCapacityAndExpiredBeforeSend(t *testing.T) {
	m := newModel(registry(t, "v"))
	for i := 0; i < 100; i++ {
		m.enqueue(batch(t, m.r, fmt.Sprint(i), "v1"))
	}
	started, release := make(chan struct{}), make(chan struct{})
	r := runner(t, m, senderFunc(func(ctx context.Context, _ Publication) (Result, error) {
		close(started)
		<-release
		return Result{Outcome: Acknowledged}, nil
	}), 1)
	done := make(chan error, 1)
	go func() { done <- r.Once(context.Background()) }()
	<-started
	if e := r.Once(context.Background()); e != nil {
		t.Fatal(e)
	}
	m.mu.Lock()
	calls := m.claims
	m.mu.Unlock()
	if calls != 1 {
		t.Fatal("claimed while saturated", calls)
	}
	close(release)
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	m.expired = true
	called := false
	r = runner(t, m, senderFunc(func(context.Context, Publication) (Result, error) { called = true; return Result{}, nil }), 1)
	if !errors.Is(r.Once(context.Background()), ErrOwnership) || called {
		t.Fatal("expired send started")
	}
}
func TestDualPublicationRecovery(t *testing.T) {
	m := newModel(registry(t, "v"))
	m.enqueue(batch(t, m.r, "42", "v1", "v2"))
	effects := map[string]bool{}
	var mu sync.Mutex
	first := true
	m.ackFailure = true
	var rawByID = map[string][]byte{}
	s := senderFunc(func(_ context.Context, p Publication) (Result, error) {
		v := p.Record()
		mu.Lock()
		defer mu.Unlock()
		if old := rawByID[v.Input.ID]; old != nil && !bytes.Equal(old, v.Input.Payload) {
			t.Error("resend changed bytes")
		}
		rawByID[v.Input.ID] = v.Input.Payload
		if v.Input.Lane == "v2" && first {
			first = false
			return Result{Outcome: Retryable}, nil
		}
		effects[v.Fact.EventID] = true
		return Result{Outcome: Acknowledged}, nil
	})
	r := runner(t, m, s, 2)
	if !errors.Is(r.Once(context.Background()), ErrStorage) {
		t.Fatal("ack write split not injected")
	}
	m.mu.Lock()
	m.now = m.now.Add(3 * time.Minute)
	m.mu.Unlock()
	if e := runner(t, m, s, 2).Once(context.Background()); e != nil {
		t.Fatal(e)
	}
	if len(effects) != 1 || len(rawByID) != 2 {
		t.Fatal("duplicate durable model effect")
	}
	for _, v := range m.rows {
		if v.state != "PUBLISHED" {
			t.Fatal(v.state)
		}
	}
}
func TestVersionSwitchReplay(t *testing.T) {
	r := registry(t, "v")
	p := batch(t, r, "42", "v1", "v2")
	records := p.Records()
	effects := map[string]bool{}
	selected := "v1"
	apply := func(v Record) {
		if v.Input.Lane != selected {
			return
		}
		effects[v.Fact.EventID] = true
	}
	apply(records[1])
	if len(effects) != 0 {
		t.Fatal("unsupported version poisoned history")
	}
	apply(records[0])
	selected = "v2"
	apply(records[1])
	if len(effects) != 1 {
		t.Fatal("replay duplicated")
	}
	fresh := batch(t, r, "42", "v2")
	apply(fresh.Records()[0])
	if len(effects) != 2 {
		t.Fatal("unprocessed backlog lost")
	}
}
func TestOrderedStreams(t *testing.T) {
	m := newModel(registry(t, "v"))
	a, b := batch(t, m.r, "42", "v1", "v2"), batch(t, m.r, "42", "v1", "v2")
	m.enqueue(a)
	m.enqueue(b)
	m.enqueue(batch(t, m.r, "independent", "v1"))
	m.rows[0].state = "FAILED"
	var seen []Record
	var mu sync.Mutex
	r := runner(t, m, senderFunc(func(_ context.Context, p Publication) (Result, error) {
		mu.Lock()
		seen = append(seen, p.Record())
		mu.Unlock()
		return Result{Outcome: Acknowledged}, nil
	}), 4)
	if e := r.Once(context.Background()); e != nil {
		t.Fatal(e)
	}
	if e := r.Once(context.Background()); e != nil {
		t.Fatal(e)
	}
	for _, v := range seen {
		if v.Fact.AggregateKey == "42" && v.Input.Lane == "v1" {
			t.Fatal("failed barrier bypassed")
		}
	}
	if len(seen) != 3 {
		t.Fatal("sibling/independent progress", len(seen))
	}
}
func TestOutageIdlePollingAndStaleCompletion(t *testing.T) {
	m := newModel(registry(t, "v"))
	m.enqueue(batch(t, m.r, "42", "v1"))
	sends := 0
	r := runner(t, m, senderFunc(func(context.Context, Publication) (Result, error) { sends++; return Result{Outcome: Retryable}, nil }), 1)
	for i := 0; i < 6; i++ {
		if e := r.Once(context.Background()); e != nil {
			t.Fatal(e)
		}
	}
	if sends != 1 || m.rows[0].failures != 1 {
		t.Fatal("polling consumed retries")
	}
	m.now = m.now.Add(time.Hour)
	cs, e := m.ClaimHeads(context.Background(), 1, "a", time.Second)
	if e != nil || len(cs) != 1 {
		t.Fatal(e)
	}
	m.now = m.now.Add(time.Second * 2)
	next, _ := m.ClaimHeads(context.Background(), 1, "b", time.Minute)
	if len(next) != 1 || !errors.Is(m.Complete(context.Background(), cs[0], Ack{}), ErrOwnership) {
		t.Fatal("stale owner accepted")
	}
}

func TestCanonicalKeyAndLegacyOpaqueBytes(t *testing.T) {
	validate := func(b json.RawMessage) error {
		if !json.Valid(b) {
			return ErrInvalid
		}
		return nil
	}
	r, e := NewRegistry("legacy-review", []Mapping{{KeyFormat: DecimalKey, Producer: "synthetic", Kind: "submission", Type: "legacy-judge", Destination: "judge.jobs", Lane: "jobs", Cohort: "jobs", Legacy: true, ValidateData: validate}})
	if e != nil {
		t.Fatal(e)
	}
	f := Fact{ID: "legacy-row-1", Producer: "synthetic", Kind: "submission", AggregateKey: "42", Time: time.Now().UTC()}
	raw := []byte(` {"attempt_id":"synthetic","correlation_id":false,"future_property":true} `)
	v := Input{ID: "legacy-pub-1", Type: "legacy-judge", Destination: "judge.jobs", Lane: "jobs", Key: "42", Payload: raw}
	p, e := r.Prepare(f, []Input{v})
	if e != nil || !bytes.Equal(p.Records()[0].Input.Payload, raw) {
		t.Fatal("legacy bytes or unrelated diagnostics rejected", e)
	}
	for _, key := range []string{"042", "+42", "0", "-1", "9223372036854775808"} {
		f.AggregateKey = key
		v.Key = key
		if _, e := r.Prepare(f, []Input{v}); e == nil {
			t.Fatal("noncanonical key", key)
		}
	}
	_, e = NewRegistry("conflict", []Mapping{{KeyFormat: DecimalKey, Producer: "p", Kind: "k", Type: "a", Destination: "d", Lane: "one", Cohort: "c", Legacy: true, ValidateData: validate}, {KeyFormat: OpaqueKey, Producer: "p", Kind: "k", Type: "b", Destination: "d", Lane: "one", Cohort: "c", Legacy: true, ValidateData: validate}})
	if e != ErrMapping {
		t.Fatal("cross-type key policy mismatch")
	}
	_, e = NewRegistry("conflict", []Mapping{{KeyFormat: DecimalKey, Producer: "p", Kind: "k", Type: "a", Destination: "d", Lane: "one", Cohort: "c", Legacy: true, ValidateData: validate}, {KeyFormat: DecimalKey, Producer: "p", Kind: "k", Type: "b", Destination: "d", Lane: "two", Cohort: "c", Legacy: true, ValidateData: validate}})
	if e != ErrMapping {
		t.Fatal("cross-type cohort mismatch")
	}
}

type tickClock struct{ tick chan time.Time }

func (c tickClock) After(time.Duration) <-chan time.Time { return c.tick }

type lostRenewStore struct{ *modelStore }

func (l lostRenewStore) Renew(context.Context, Claim, time.Duration) error { return ErrOwnership }
func TestRenewalLossCancelsBoundedWork(t *testing.T) {
	m := newModel(registry(t, "v"))
	m.enqueue(batch(t, m.r, "42", "v1"))
	clock := tickClock{make(chan time.Time, 1)}
	started := make(chan struct{})
	stopped := make(chan struct{})
	s := senderFunc(func(ctx context.Context, _ Publication) (Result, error) {
		close(started)
		<-ctx.Done()
		close(stopped)
		return Result{}, ErrUncertain
	})
	r, e := NewRunner(lostRenewStore{m}, s, clock, DefaultPolicy(), "owner")
	if e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { done <- r.Once(context.Background()) }()
	<-started
	clock.tick <- time.Now()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("renewal loss did not cancel")
	}
	<-done
}
func TestUnhealthyStopsNewClaims(t *testing.T) {
	m := newModel(registry(t, "v"))
	m.enqueue(batch(t, m.r, "42", "v1"))
	r := runner(t, m, senderFunc(func(context.Context, Publication) (Result, error) { return Result{}, ErrUnhealthy }), 1)
	if !errors.Is(r.Once(context.Background()), ErrUnhealthy) {
		t.Fatal("unhealthy not propagated")
	}
	before := m.claims
	if r.Once(context.Background()) != ErrUnhealthy || m.claims != before {
		t.Fatal("new claims after unhealthy cleanup")
	}
}

func TestRegistryFingerprintAndCrossFactLane(t *testing.T) {
	r := registry(t, "reviewed")
	var ms []Mapping
	for _, m := range r.mappings {
		ms = append(ms, m)
	}
	reverse := append([]Mapping(nil), ms...)
	for i, j := 0, len(reverse)-1; i < j; i, j = i+1, j-1 {
		reverse[i], reverse[j] = reverse[j], reverse[i]
	}
	same, e := NewRegistry("reviewed", reverse)
	if e != nil || same.Fingerprint() != r.Fingerprint() {
		t.Fatal("registration order changed fingerprint", e)
	}
	for i := range ms {
		if ms[i].Cohort == "first" {
			ms[i].Lane = "conflicting"
		}
	}
	changed, e := NewRegistry("reviewed", ms)
	if e != nil || changed.Fingerprint() == r.Fingerprint() {
		t.Fatal("lane drift not fingerprinted", e)
	}
	rec := batch(t, r, "42", "v1").Records()[0]
	rec.Sequence = 1
	if _, e = changed.FromRecord(rec); !errors.Is(e, ErrMapping) {
		t.Fatal("conflicting registry accepted", e)
	}
	ms[0].Cohort = "same-cohort"
	ms[1].Cohort = "same-cohort"
	ms[0].Lane = "a"
	ms[1].Lane = "b"
	if _, e = NewRegistry("reviewed", ms); !errors.Is(e, ErrMapping) {
		t.Fatal("cross-fact mapping conflict accepted", e)
	}
}

func TestLongDependencyOutageUsesCappedBackoff(t *testing.T) {
	for _, outcome := range []Outcome{Retryable, Uncertain, Deferred} {
		t.Run(string(outcome), func(t *testing.T) {
			m := newModel(registry(t, "reviewed"))
			m.enqueue(batch(t, m.r, "42", "v1"))
			sends := 0
			r := runner(t, m, senderFunc(func(context.Context, Publication) (Result, error) { sends++; return Result{Outcome: outcome}, nil }), 1)
			r.policy.Jitter = func() float64 { return 1 }
			for i := 0; i < 20; i++ {
				if e := r.Once(context.Background()); e != nil {
					t.Fatal(e)
				}
				if sends != i+1 || m.rows[0].retries != i+1 || m.rows[0].state != "RETRY_WAIT" {
					t.Fatal("retry lost")
				}
				delay := m.rows[0].due.Sub(m.now)
				if delay != r.policy.Backoff(i) {
					t.Fatal("wrong durable retry step", delay)
				}
				for j := 0; j < 5; j++ {
					if e := r.Once(context.Background()); e != nil {
						t.Fatal(e)
					}
				}
				if sends != i+1 {
					t.Fatal("idle polls sent")
				}
				m.now = m.rows[0].due
			}
			r.sender = senderFunc(func(context.Context, Publication) (Result, error) { return Result{Outcome: Acknowledged}, nil })
			if e := r.Once(context.Background()); e != nil || m.rows[0].state != "PUBLISHED" {
				t.Fatal("recovery failed", e)
			}
		})
	}
}

func TestSchedulerIndependentSlotsAndBacklog(t *testing.T) {
	m := newModel(registry(t, "v"))
	m.enqueue(batch(t, m.r, "slow", "v1"))
	for i := 0; i < 24; i++ {
		m.enqueue(batch(t, m.r, fmt.Sprint(i), "v1"))
	}
	slow, finished := make(chan struct{}), make(chan struct{}, 24)
	r := runner(t, m, senderFunc(func(ctx context.Context, p Publication) (Result, error) {
		if p.Record().Fact.AggregateKey == "slow" {
			close(slow)
			<-ctx.Done()
			return Result{}, ErrUncertain
		}
		finished <- struct{}{}
		return Result{Outcome: Acknowledged}, nil
	}), 2)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	select {
	case <-slow:
	case <-time.After(time.Second):
		t.Fatal("slow slot not started")
	}
	if e := r.Run(ctx); !errors.Is(e, ErrInvalid) {
		t.Fatal("two Run owners accepted", e)
	}
	for i := 0; i < 24; i++ {
		select {
		case <-finished:
		case <-time.After(time.Second):
			t.Fatal("fast slot waited for batch or poll", i)
		}
	}
	cancel()
	select {
	case e := <-done:
		if !errors.Is(e, context.Canceled) {
			t.Fatal(e)
		}
	case <-time.After(time.Second):
		t.Fatal("shutdown not bounded")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, row := range m.rows {
		if row.state == "PUBLISHED" {
			count++
		}
	}
	if count != 24 || len(r.slots) != 0 {
		t.Fatal("backlog lost or slots retained", count)
	}
}

func TestDispatchStateAndDurableUncertaintyModel(t *testing.T) {
	ctx := context.Background()
	m := newModel(registry(t, "v"))
	m.enqueue(batch(t, m.r, "one", "v1"))
	cs, _ := m.ClaimHeads(ctx, 1, "a", time.Minute)
	c := cs[0]
	if e := m.Complete(ctx, c, Ack{}); !errors.Is(e, ErrOwnership) {
		t.Fatal("completion without preflight", e)
	}
	for _, o := range []Outcome{Uncertain, Retryable} {
		if e := m.Retry(ctx, c, 0, o); !errors.Is(e, ErrOwnership) {
			t.Fatal("fabricated outcome", e)
		}
	}
	if _, e := m.Preflight(ctx, c, time.Second); e != nil {
		t.Fatal(e)
	}
	for _, ack := range []Ack{{Partition: -1}, {Offset: -1}} {
		if e := m.Complete(ctx, c, ack); !errors.Is(e, ErrInvalid) {
			t.Fatal("bad coordinates", e)
		}
	}
	if e := m.Release(ctx, c); !errors.Is(e, ErrOwnership) {
		t.Fatal("unresolved dispatch released", e)
	}
	if e := m.Retry(ctx, c, 0, Deferred); !errors.Is(e, ErrOwnership) {
		t.Fatal("unresolved dispatch deferred", e)
	}
	m.ackFailure = true
	if e := m.Complete(ctx, c, Ack{}); !errors.Is(e, ErrStorage) {
		t.Fatal(e)
	}
	m.now = m.now.Add(2 * time.Minute)
	cs, _ = m.ClaimHeads(ctx, 1, "b", time.Minute)
	if len(cs) != 1 || m.rows[0].uncertain != 1 {
		t.Fatal("expired dispatch not counted")
	}
	if e := m.Complete(ctx, c, Ack{}); !errors.Is(e, ErrOwnership) {
		t.Fatal("old generation completed", e)
	}
	m.now = m.now.Add(2 * time.Minute)
	cs, _ = m.ClaimHeads(ctx, 1, "c", time.Minute)
	if len(cs) != 1 || m.rows[0].uncertain != 1 {
		t.Fatal("undispatched expiry counted")
	}
	c = cs[0]
	if _, e := m.Preflight(ctx, c, time.Second); e != nil {
		t.Fatal(e)
	}
	if e := m.Retry(ctx, c, 0, Retryable); e != nil {
		t.Fatal(e)
	}
	cs, _ = m.ClaimHeads(ctx, 1, "d", time.Minute)
	if len(cs) != 1 || m.rows[0].uncertain != 1 || m.rows[0].failures != 1 {
		t.Fatal("known failure became uncertainty")
	}
	if e := m.Retry(ctx, cs[0], 0, Deferred); e != nil {
		t.Fatal("undispatched deferral", e)
	}
}
