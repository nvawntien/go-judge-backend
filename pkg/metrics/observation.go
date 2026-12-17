package metrics

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"
)

type Sample struct {
	Pending, OldestAge, Exhausted, Lag float64
	Group, Topic                       string
}
type Source struct {
	Name string
	Read func(context.Context) (Sample, error)
}

func sourceName(name string) string {
	return category(name, "application_health", "outbox", "kafka_lag")
}
func (r *Registry) invalidate(source string) {
	switch source {
	case "outbox":
		r.outboxPending.Reset()
		r.outboxAge.Reset()
		r.outboxExhausted.Reset()
	case "kafka_lag":
		r.lag.Reset()
	}
	r.observationSuccess.WithLabelValues(source).Set(0)
}
func (r *Registry) Observe(source string, sample Sample, err error, now time.Time) {
	if r == nil {
		return
	}
	source = sourceName(source)
	valid := func(value float64) bool { return value >= 0 && !math.IsNaN(value) && !math.IsInf(value, 0) }
	if source == "outbox" && (!valid(sample.Pending) || !valid(sample.OldestAge) || !valid(sample.Exhausted) || sample.Exhausted > sample.Pending) {
		err = errors.New("invalid outbox observation")
	}
	if source == "kafka_lag" && !valid(sample.Lag) {
		err = errors.New("invalid lag observation")
	}
	if err != nil {
		r.invalidate(source)
		return
	}
	switch source {
	case "outbox":
		r.outboxPending.WithLabelValues().Set(sample.Pending)
		r.outboxAge.WithLabelValues().Set(sample.OldestAge)
		r.outboxExhausted.WithLabelValues().Set(sample.Exhausted)
	case "kafka_lag":
		r.lag.WithLabelValues(category(sample.Group, "judge-worker-v1", "submission-service-v1"), category(sample.Topic, "judge.submission.jobs", "judge.submission.results")).Set(sample.Lag)
	}
	r.observationSuccess.WithLabelValues(source).Set(1)
	r.observationLast.WithLabelValues(source).Set(float64(now.UnixNano()) / 1e9)
}

// Observer bounds source time and admits at most one active read per source.
// A late result is discarded. A noncooperative read cannot spawn overlapping
// work or overwrite a timeout with stale success.
type Observer struct {
	registry *Registry
	sources  []Source
	mu       sync.Mutex
	cycle    sync.Mutex
	busy     map[string]bool
}

func NewObserver(registry *Registry, sources ...Source) *Observer {
	return &Observer{registry: registry, sources: sources, busy: map[string]bool{}}
}
func (o *Observer) Cycle(ctx context.Context, timeout time.Duration) {
	if !o.cycle.TryLock() {
		return
	}
	defer o.cycle.Unlock()
	for _, source := range o.sources {
		if ctx.Err() != nil {
			return
		}
		name := sourceName(source.Name)
		o.mu.Lock()
		active := o.busy[name]
		if !active {
			o.busy[name] = true
		}
		o.mu.Unlock()
		if active {
			o.registry.Observe(name, Sample{}, errors.New("observation still running"), time.Now())
			continue
		}
		child, cancel := context.WithTimeout(ctx, timeout)
		type result struct {
			sample Sample
			err    error
		}
		returned := make(chan result, 1)
		go func(source Source) {
			value := result{err: errors.New("observation unavailable")}
			defer func() {
				if recover() != nil {
					value = result{err: errors.New("observation unavailable")}
				}
				returned <- value
				o.mu.Lock()
				o.busy[name] = false
				o.mu.Unlock()
			}()
			value.sample, value.err = source.Read(child)
		}(source)
		select {
		case value := <-returned:
			if child.Err() != nil {
				value.err = child.Err()
			}
			o.registry.Observe(name, value.sample, value.err, time.Now())
		case <-child.Done():
			o.registry.Observe(name, Sample{}, child.Err(), time.Now())
		}
		cancel()
	}
}
func (o *Observer) Run(ctx context.Context, interval, timeout time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		o.Cycle(ctx, timeout)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
