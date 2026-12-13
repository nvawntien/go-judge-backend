package realtime

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/google/uuid"
)

const c06LatencyTarget = 10 * time.Second

type c06Observation struct {
	at     time.Time
	status string
}

type c06Sample struct {
	owner, tab, round int // Fixture ordinals, never logged recipient IDs.
	version           int64
	commitStarted     time.Time
	commitAck         time.Time
	observation       c06Observation
	observationWindow time.Duration
}

type c06Summary struct {
	expected, received, timedOut, cutShort, missing, failed, slow int
	p95, maximum                                                  time.Duration
}

func observeC06Frame(reader *bufio.Reader, want string) c06Observation {
	for {
		frame, err := readC04Frame(reader)
		observedAt := time.Now()
		if err != nil {
			var timeout net.Error
			switch {
			case errors.Is(err, context.DeadlineExceeded), errors.As(err, &timeout) && timeout.Timeout():
				return c06Observation{status: "timeout"}
			case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF):
				return c06Observation{status: "missing"}
			default:
				return c06Observation{status: "read_failed"}
			}
		}
		if frame == heartbeatFrame {
			continue
		}
		if frame != want {
			return c06Observation{status: "unexpected_frame"}
		}
		return c06Observation{at: observedAt, status: "received"}
	}
}

func (s c06Sample) result() (time.Duration, string) {
	if s.observation.status != "received" {
		return 0, s.observation.status
	}
	if s.commitStarted.IsZero() || s.commitAck.IsZero() || s.commitAck.Before(s.commitStarted) ||
		s.observation.at.IsZero() || s.observation.at.Before(s.commitStarted) {
		return 0, "unconfirmed_commit_or_invalid_time"
	}
	return s.observation.at.Sub(s.commitStarted), "received"
}

func summarizeC06(samples []c06Sample) c06Summary {
	summary := c06Summary{expected: len(samples)}
	durations := make([]time.Duration, 0, len(samples))
	for _, sample := range samples {
		elapsed, status := sample.result()
		switch status {
		case "received":
			durations = append(durations, elapsed)
			if elapsed > c06LatencyTarget {
				summary.slow++
			}
		case "timeout":
			summary.timedOut++
		case "round_cut_short":
			summary.cutShort++
		case "", "missing":
			summary.missing++
		default:
			summary.failed++
		}
	}
	summary.received = len(durations)
	slices.Sort(durations)
	if n := len(durations); n != 0 {
		summary.maximum = durations[n-1]
		// Treat every failure as worse than every observed latency. A missing
		// p95 rank remains unmeasured, and any failure separately fails the run.
		rank := (95*len(samples) + 99) / 100
		if rank <= n {
			summary.p95 = durations[rank-1]
		}
	}
	return summary
}

func (s c06Summary) passes() bool {
	return s.expected > 0 && s.received == s.expected && s.p95 <= c06LatencyTarget
}

func reportC06Samples(t *testing.T, samples []c06Sample) {
	t.Helper()
	for _, sample := range samples {
		elapsed, status := sample.result()
		if status == "" {
			status = "not_attempted"
		}
		ack := "unconfirmed"
		if !sample.commitAck.IsZero() && !sample.commitStarted.IsZero() && !sample.commitAck.Before(sample.commitStarted) {
			ack = sample.commitAck.Sub(sample.commitStarted).String()
		}
		latency := "unmeasured"
		if status == "received" {
			latency = elapsed.String()
		}
		t.Logf("C06 sample owner=%d tab=%d round=%d version=%d status=%s latency=%s commit_ack=%s observation_window=%s",
			sample.owner, sample.tab, sample.round, sample.version, status, latency, ack, sample.observationWindow)
	}
	summary := summarizeC06(samples)
	p95 := "unmeasured"
	if summary.expected > 0 && summary.received >= (95*summary.expected+99)/100 {
		p95 = summary.p95.String()
	}
	result := fmt.Sprintf("expected=%d received=%d timed_out=%d round_cut_short=%d missing=%d failed=%d over_target=%d p95=%s max_observed=%s",
		summary.expected, summary.received, summary.timedOut, summary.cutShort, summary.missing, summary.failed, summary.slow, p95, summary.maximum)
	t.Log("C06 nearest-rank " + result)
	if !summary.passes() {
		t.Error("C06 latency acceptance failed: " + result)
	}
}

func TestC06LatencyNearestRank(t *testing.T) {
	start := time.Now()
	samples := make([]c06Sample, 0, 20)
	for i := 20; i > 0; i-- {
		elapsed := time.Duration(i) * time.Second / 2
		if i == 19 {
			elapsed = c06LatencyTarget
		}
		if i == 20 {
			elapsed = c06LatencyTarget + time.Second
		}
		samples = append(samples, measuredC06Sample(start, elapsed))
	}
	got := summarizeC06(samples)
	if !got.passes() || got.p95 != c06LatencyTarget || got.maximum != 11*time.Second || got.slow != 1 ||
		samples[0].observation.at.Sub(start) != 11*time.Second {
		t.Fatalf("unexpected nearest rank or mutated samples: %+v", got)
	}
	samples[1] = measuredC06Sample(start, 10*time.Second+time.Nanosecond)
	if got := summarizeC06(samples); got.passes() || got.p95 != 10*time.Second+time.Nanosecond {
		t.Fatalf("p95 above target passed: %+v", got)
	}
	if summarizeC06(nil).passes() {
		t.Fatal("accepted an empty measurement")
	}
}

func TestC06LatencyKeepsFailedAndMissingSamples(t *testing.T) {
	start := time.Now()
	samples := make([]c06Sample, 20)
	for i := range samples {
		samples[i] = measuredC06Sample(start, time.Second)
	}
	samples[0].observation = c06Observation{status: "timeout"}
	if got := summarizeC06(samples); got.passes() || got.expected != 20 || got.received != 19 || got.timedOut != 1 ||
		got.p95 != time.Second {
		t.Fatalf("a timeout was lost: %+v", got)
	}
	samples[1].observation = c06Observation{status: "missing"}
	samples[2].observation = c06Observation{status: "unexpected_frame"}
	samples[5].observation = c06Observation{status: "round_cut_short"}
	samples[3].commitAck = time.Time{}
	samples[4].observation.at = start.Add(-time.Nanosecond)
	if got := summarizeC06(samples); got.passes() || got.expected != 20 || got.received != 14 || got.timedOut != 1 || got.cutShort != 1 ||
		got.missing != 1 || got.failed != 3 || got.p95 != 0 {
		t.Fatalf("incomplete run produced an acceptable percentile: %+v", got)
	}
}

func measuredC06Sample(start time.Time, elapsed time.Duration) c06Sample {
	return c06Sample{
		commitStarted: start, commitAck: start.Add(2 * time.Second),
		observation: c06Observation{at: start.Add(elapsed), status: "received"},
	}
}

func TestC06ObservationRequiresMatchingCompleteFrame(t *testing.T) {
	want := replicaChangedFrame(9007199254740993)
	for _, tc := range []struct{ name, input, status string }{
		{"changed after heartbeat", heartbeatFrame + want, "received"},
		{"wrong version", replicaChangedFrame(9007199254740992), "unexpected_frame"},
		{"snapshot instead of change", replicaSnapshotFrame(9007199254740993, 0), "unexpected_frame"},
		{"missing", heartbeatFrame, "missing"},
		{"truncated", strings.TrimSuffix(want, "\n"), "missing"},
		{"oversized", strings.Repeat("x", 4096) + "\n\n", "read_failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := observeC06Frame(bufio.NewReaderSize(strings.NewReader(tc.input), 4096), want)
			if got.status != tc.status || got.at.IsZero() == (got.status == "received") {
				t.Fatalf("observation = %+v, want %s", got, tc.status)
			}
		})
	}
	got := observeC06Frame(bufio.NewReader(iotest.ErrReader(timeoutC06Error{})), want)
	if got.status != "timeout" {
		t.Fatalf("observation = %+v, want timeout", got)
	}
}

type timeoutC06Error struct{}

func (timeoutC06Error) Error() string   { return "timeout" }
func (timeoutC06Error) Timeout() bool   { return true }
func (timeoutC06Error) Temporary() bool { return false }

func TestC06PerformancePlanBounds(t *testing.T) {
	plan := c06PerformancePlan{
		Owners: make([]c06OwnerSeed, 2), TabsPerOwner: 3, Rounds: 10, RoundTimeout: 15 * time.Second,
		MaxPoolConnections: 4, MaxHeapGrowthBytes: 32 << 20,
	}
	for i := range plan.Owners {
		owner := &plan.Owners[i]
		owner.Owner, owner.Version = uuid.New(), int64(i*50)
		owner.Items = make([]uuid.UUID, 10)
		if i == 0 {
			owner.Items = make([]uuid.UUID, 12)
		}
		for j := range owner.Items {
			owner.Items[j] = uuid.New()
		}
	}
	if err := plan.validate(); err != nil {
		t.Fatalf("valid plan: %v", err)
	}
	for _, tc := range []struct {
		name string
		edit func(*c06PerformancePlan)
	}{
		{"one owner", func(p *c06PerformancePlan) { p.Owners = p.Owners[:1] }},
		{"zero tabs", func(p *c06PerformancePlan) { p.TabsPerOwner = 0 }},
		{"insufficient sample plan", func(p *c06PerformancePlan) { p.Rounds = 1 }},
		{"not enough time to see a slow sample", func(p *c06PerformancePlan) { p.RoundTimeout = 10 * time.Second }},
		{"pool over budget", func(p *c06PerformancePlan) { p.MaxPoolConnections = 5 }},
		{"missing heap limit", func(p *c06PerformancePlan) { p.MaxHeapGrowthBytes = 0 }},
		{"overlapping versions", func(p *c06PerformancePlan) { p.Owners[1].Version = 2 }},
		{"missing unread item", func(p *c06PerformancePlan) { p.Owners[0].Items = p.Owners[0].Items[:11] }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := plan
			bad.Owners = slices.Clone(plan.Owners)
			tc.edit(&bad)
			if bad.validate() == nil {
				t.Fatal("invalid plan was accepted")
			}
		})
	}
}
