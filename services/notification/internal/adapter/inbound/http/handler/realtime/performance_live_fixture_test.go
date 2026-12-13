package realtime

import (
	"context"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/adapter/outbound/stream"
	"go-judge-system/services/notification/internal/application/port/outbound"
	usecase "go-judge-system/services/notification/internal/application/usecase/realtime"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/testkit"
)

type c06OwnerSeed struct {
	Owner   uuid.UUID
	Version int64
	Items   []uuid.UUID // One ordinary unread item per round; two extra for the first owner.
}

type c06PerformancePlan struct {
	Owners               []c06OwnerSeed
	TabsPerOwner, Rounds int
	RoundTimeout         time.Duration
	MaxPoolConnections   int32
	MaxHeapGrowthBytes   uint64
}

type c06FixtureResources struct {
	AuthorizationRef, SourceSHA string
	Nodes                       [2]c04ReplicaResource
	QueryMeters                 [2]*c06QueryMeter
	Plan                        c06PerformancePlan
}

// Central sets a dedicated meter on each pool's ConnConfig.Tracer before opening
// the pool. Count pgx query operations, including transaction commands, no SQL or arguments.
type c06QueryMeter struct {
	calls, active, peak atomic.Int64
}

func (m *c06QueryMeter) TraceQueryStart(ctx context.Context, _ *pgx.Conn, _ pgx.TraceQueryStartData) context.Context {
	m.calls.Add(1)
	trackC06Peak(&m.peak, m.active.Add(1))
	return ctx
}

func (m *c06QueryMeter) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {
	m.active.Add(-1)
}

func trackC06Peak(peak *atomic.Int64, observed int64) {
	for previous := peak.Load(); observed > previous; previous = peak.Load() {
		if peak.CompareAndSwap(previous, observed) {
			return
		}
	}
}

type c06MeteredReader struct {
	*postgres.RevisionReader
	calls, active, peak, elapsed, batch atomic.Int64
	badBatch                            atomic.Bool
}

func (r *c06MeteredReader) Versions(ctx context.Context, owners []uuid.UUID) (map[uuid.UUID]int64, error) {
	start := time.Now()
	r.calls.Add(1)
	trackC06Peak(&r.peak, r.active.Add(1))
	defer func() {
		r.elapsed.Add(int64(time.Since(start)))
		r.active.Add(-1)
	}()
	trackC06Peak(&r.batch, int64(len(owners)))
	seen := make(map[uuid.UUID]struct{}, len(owners))
	for _, owner := range owners {
		seen[owner] = struct{}{}
	}
	if len(seen) != len(owners) {
		r.badBatch.Store(true)
	}
	return r.RevisionReader.Versions(ctx, owners)
}

func (p c06PerformancePlan) validate() error {
	limits := stream.DefaultLimits()
	if p.TabsPerOwner != limits.PerOwner || len(p.Owners) < 2 || len(p.Owners) > limits.Connections/p.TabsPerOwner ||
		p.Rounds < 1 || p.Rounds > 30 || len(p.Owners)*p.Rounds < 20 ||
		p.RoundTimeout <= c06LatencyTarget || p.RoundTimeout > 30*time.Second ||
		p.MaxPoolConnections < 1 || p.MaxPoolConnections > int32(limits.Workers) || p.MaxHeapGrowthBytes == 0 {
		return errors.New("C06 requires a bounded central plan with multiple owners, default per-owner load and at least 20 commits")
	}
	seen := make(map[uuid.UUID]bool)
	for i, owner := range p.Owners {
		items := p.Rounds
		if i == 0 {
			items += 2
		}
		if owner.Version < 0 || owner.Version > math.MaxInt64-int64(items) || len(owner.Items) != items {
			return errors.New("C06 seed must have enough items and version headroom")
		}
		// Distinct version ranges make a version leaked from another owner detectable.
		for _, other := range p.Owners[:i] {
			if owner.Version <= other.Version+int64(len(other.Items)) && other.Version <= owner.Version+int64(items) {
				return errors.New("C06 seed owners must have disjoint version ranges")
			}
		}
		for _, id := range append([]uuid.UUID{owner.Owner}, owner.Items...) {
			if id == uuid.Nil || seen[id] {
				return errors.New("C06 seed IDs must be distinct and non-zero")
			}
			seen[id] = true
		}
	}
	return nil
}

// runC06OwningRealtimePerformanceFixture is called only by a future Central
// enrolled wrapper. It allocates no listeners or pools and reads no credentials.
// The caller owns rejected resources and independently verifies cleanup after return.
func runC06OwningRealtimePerformanceFixture(t *testing.T, ctx context.Context, r c06FixtureResources) {
	t.Helper()
	if err := r.Plan.validate(); err != nil {
		t.Fatal(err)
	}
	deadline, bounded := ctx.Deadline()
	if !bounded || time.Until(deadline) > 5*time.Minute {
		t.Fatal("C06 requires a central deadline within the approved resource window")
	}
	endpoints, err := validateC04Enrollment(ctx, r.AuthorizationRef, r.SourceSHA, r.Nodes)
	if err != nil {
		t.Fatal(err)
	}
	for i, node := range r.Nodes {
		tracer, ok := node.Pool.Config().ConnConfig.Tracer.(*c06QueryMeter)
		if !ok || tracer == nil || tracer != r.QueryMeters[i] || r.QueryMeters[0] == r.QueryMeters[1] ||
			node.Pool.Config().MaxConns > r.Plan.MaxPoolConnections {
			t.Fatal("C06 needs separately metered pools within the approved connection budget")
		}
	}
	for i, node := range r.Nodes {
		meter := r.QueryMeters[i]
		t.Cleanup(func() {
			if err := node.Listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Errorf("C06 listener cleanup: %T", err)
			}
			if node.Pool.Stat().AcquiredConns() != 0 || meter.active.Load() != 0 {
				t.Error("C06 acquired connections did not drain")
			}
			node.Pool.Close()
			if node.Pool.Stat().TotalConns() != 0 {
				t.Error("C06 pool connections did not close")
			}
		})
	}
	for _, node := range r.Nodes {
		verifyC04OwningNode(t, ctx, node, r.SourceSHA)
	}

	var readers [2]*c06MeteredReader
	var servers [2]c04HTTP
	var hubs [2]*stream.Hub
	var cutoffs [2]*testkit.Revocations
	limits := stream.DefaultLimits()
	for i, node := range r.Nodes {
		readers[i] = &c06MeteredReader{RevisionReader: postgres.NewRevisionReader(node.Pool)}
		clock := c04Clock{}
		cutoffs[i] = new(testkit.Revocations)
		keys, err := auth.NewTickets([]byte(ticketKey), ticketIssuer, ticketKID)
		if err != nil {
			t.Fatal("C06 ticket policy setup failed")
		}
		hubs[i], err = stream.NewHub(readers[i], clock, cutoffs[i], limits)
		if err != nil {
			t.Fatal("C06 hub setup failed")
		}
		tickets := usecase.NewTicketService(keys, clock, cutoffs[i])
		snapshots := usecase.NewSnapshotService(readers[i], clock, cutoffs[i])
		handler := NewStreamHandler(tickets, snapshots, hubs[i], clock, cutoffs[i], testOrigin)
		servers[i] = startC04HTTP(t, ctx, node.Listener, endpoints[i], handler, hubs[i], tickets, nil)
	}

	plan := r.Plan
	actors := make([]auth.Actor, len(plan.Owners))
	var tabs [2][][]c04WireStream
	for i := range tabs {
		tabs[i] = make([][]c04WireStream, len(actors))
	}
	heapBaseline := c06Heap()
	heapPeak := heapBaseline
	for owner, seed := range plan.Owners {
		now := time.Now()
		actors[owner] = auth.Actor{UserID: seed.Owner, Role: auth.User, SessionIAT: now.Add(-time.Minute).Unix(),
			SessionEXP: now.Add(streamLifetime).Unix(), TrustedIngress: true}
		for i, server := range servers {
			for range plan.TabsPerOwner {
				wire := server.connect(t, ctx, actors[owner], "", replicaSnapshotFrame(seed.Version, int64(len(seed.Items))))
				tabs[i][owner] = append(tabs[i][owner], wire)
			}
		}
	}
	heapPeak = max(heapPeak, c06Heap())
	for i, server := range servers {
		response, err := server.client.Do(server.request(t, ctx, actors[0], ""))
		if err != nil {
			t.Fatalf("C06 capacity probe on node %d failed: %T", i, err)
		}
		_ = response.Body.Close()
		if response.StatusCode != http.StatusTooManyRequests {
			t.Fatalf("C06 capacity probe on node %d: HTTP %d", i, response.StatusCode)
		}
	}

	samples := make([]c06Sample, len(actors)*plan.TabsPerOwner*plan.Rounds)
	for i := range samples {
		round, owner, tab := i/(len(actors)*plan.TabsPerOwner), (i/plan.TabsPerOwner)%len(actors), i%plan.TabsPerOwner
		samples[i] = c06Sample{owner: owner, tab: tab, round: round, version: plan.Owners[owner].Version + int64(round+1)}
	}
	defer reportC06Samples(t, samples)
	started := time.Now()
	pollTimeStarts := [2]int64{readers[0].elapsed.Load(), readers[1].elapsed.Load()}
	pollStarts := [2]int64{readers[0].calls.Load(), readers[1].calls.Load()}
	dbStarts := [2]int64{r.QueryMeters[0].calls.Load(), r.QueryMeters[1].calls.Load()}
	completed := 0
	for round := range plan.Rounds {
		size := len(actors) * plan.TabsPerOwner
		results := samples[round*size : (round+1)*size]
		if !measureC06Round(ctx, plan, round, r.Nodes, tabs, results) {
			t.Errorf("C06 round %d failed a write, frame or deadline check", round)
			break
		}
		completed++
		heapPeak = max(heapPeak, c06Heap())
	}
	elapsed := time.Since(started)
	for i, reader := range readers {
		polls := reader.calls.Load() - pollStarts[i]
		queries := r.QueryMeters[i].calls.Load() - dbStarts[i]
		stat := r.Nodes[i].Pool.Stat()
		t.Logf("C06 node=%d owners=%d tabs_per_owner=%d duration=%s polls=%d pgx_queries=%d poll_duration_total=%s max_batch=%d peak_poll_reads=%d peak_query_connections=%d pool_total=%d pool_acquired=%d",
			i, len(actors), plan.TabsPerOwner, elapsed, polls, queries, time.Duration(reader.elapsed.Load()-pollTimeStarts[i]), reader.batch.Load(),
			reader.peak.Load(), r.QueryMeters[i].peak.Load(), stat.TotalConns(), stat.AcquiredConns())
		// There is one possible batch per tick at the approved local limits.
		if polls == 0 || queries == 0 || polls > int64(elapsed/limits.Interval)+2 || reader.badBatch.Load() ||
			reader.peak.Load() > 1 || reader.batch.Load() > int64(len(actors)) ||
			stat.TotalConns() > plan.MaxPoolConnections || r.QueryMeters[i].peak.Load() > int64(plan.MaxPoolConnections) {
			t.Errorf("C06 node %d violated polling or pool bounds", i)
		}
	}
	for _, node := range tabs {
		for _, owner := range node {
			for _, wire := range owner {
				wire.cancel()
				_ = wire.body.Close()
			}
		}
	}
	growth := max(heapPeak, heapBaseline) - heapBaseline
	t.Logf("C06 in-process Go heap sampled at load boundaries: baseline=%d peak=%d growth=%d budget=%d",
		heapBaseline, heapPeak, growth, plan.MaxHeapGrowthBytes)
	if growth > plan.MaxHeapGrowthBytes {
		t.Error("C06 process heap growth exceeded the approved probe budget")
	}
	if completed == plan.Rounds {
		for _, hub := range hubs {
			for _, actor := range actors {
				waitForC06Slot(t, ctx, hub, actor, plan.TabsPerOwner)
			}
		}
		checkC06Lifecycle(t, ctx, servers[1], hubs[1], cutoffs[1], r.Nodes[0], actors[0], plan.Owners[0], plan.Rounds)
	} else {
		t.Log("C06 lifecycle probe not run: load phase did not reach the required seed state")
	}
}

// One write per owner per round, then every tab must observe that exact version
// before the next round. Each reader stamps immediately on parsing, not at collection.
func measureC06Round(parent context.Context, plan c06PerformancePlan, round int, nodes [2]c04ReplicaResource,
	tabs [2][][]c04WireStream, samples []c06Sample,
) bool {
	ctx, cancel := context.WithTimeout(parent, plan.RoundTimeout)
	defer cancel()
	var readers sync.WaitGroup
	var localMismatch atomic.Bool
	expired := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		defer close(expired)
		for _, node := range tabs {
			for _, owner := range node {
				for _, wire := range owner {
					wire.cancel()
				}
			}
		}
	})
	for i := range samples {
		for node := range nodes {
			sample := &samples[i]
			wire := tabs[node][sample.owner][sample.tab]
			readers.Go(func() {
				observation := observeC06Frame(wire.buf, replicaChangedFrame(sample.version))
				if node == 1 {
					sample.observation = observation
				} else if observation.status != "received" {
					localMismatch.Store(true)
				}
			})
		}
	}
	failed := false
	for i, seed := range plan.Owners {
		samplesForOwner := samples[i*plan.TabsPerOwner : (i+1)*plan.TabsPerOwner]
		version := samplesForOwner[0].version
		start, ack, err := writeC04FixtureTransition(ctx, nodes[0].Pool, seed.Owner, version, seed.Items[round:round+1], true, nil)
		for j := range samplesForOwner {
			samplesForOwner[j].commitStarted, samplesForOwner[j].commitAck = start, ack
		}
		if err != nil {
			failed = true
			// Continue scheduling other owners so the observed failures are counted.
		}
	}
	readers.Wait()
	if !stop() {
		<-expired
	}
	timedOut := ctx.Err() != nil
	deadline, _ := ctx.Deadline()
	for i := range samples {
		sample := &samples[i]
		if sample.commitAck.IsZero() {
			sample.observation.status = "commit_failed"
		} else if timedOut && sample.observation.status != "received" && sample.observation.status != "unexpected_frame" {
			sample.observationWindow = max(0, deadline.Sub(sample.commitStarted))
			sample.observation.status = "timeout"
			if sample.observationWindow < c06LatencyTarget {
				sample.observation.status = "round_cut_short"
			}
		}
		failed = failed || sample.observation.status != "received"
	}
	return !failed && !localMismatch.Load() && !timedOut
}

func c06Heap() uint64 {
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return stats.HeapAlloc
}

func checkC06Lifecycle(t *testing.T, parent context.Context, server c04HTTP, hub *stream.Hub, revocations *testkit.Revocations,
	writer c04ReplicaResource, actor auth.Actor, seed c06OwnerSeed, rounds int,
) {
	t.Helper()
	ctx, cancel := context.WithTimeout(parent, 35*time.Second)
	defer cancel()
	now := time.Now()
	actor.SessionEXP = now.Add(time.Minute).Unix()
	version := seed.Version + int64(rounds)
	// A fresh request with a future cursor gets just the current snapshot.
	// Wait for canceled load handlers to relinquish their owner slots first.
	waitForC06Slot(t, ctx, hub, actor, stream.DefaultLimits().PerOwner)
	wire := server.connect(t, ctx, actor, "9223372036854775807", replicaSnapshotFrame(version, 2))
	defer wire.body.Close()
	defer wire.cancel()
	sub, err := hub.Subscribe(ctx, actor, version)
	if err != nil {
		t.Fatalf("C06 unconsumed subscriber admission: %T", err)
	}
	defer sub.Close()
	for i := 0; i < 2; i++ {
		c04FixtureMarkRead(t, ctx, writer.Pool, seed.Owner, version+int64(i)+1, seed.Items[rounds+i:rounds+i+1], true, nil)
		wire.expect(t, replicaChangedFrame(version+int64(i)+1))
	}
	// Acquiring the hub lock after receiving the frame joins that poll's fan-out.
	waitForC06Slot(t, ctx, hub, actor, 1)
	next, err := sub.Next(ctx)
	if err != nil || next != version+2 {
		t.Fatalf("C06 unconsumed subscriber did not retain only the latest version: %d, %T", next, err)
	}
	sub.Close()
	// The original-IAT cutoff must close the stream before the next heartbeat.
	revocations.Set(actor.SessionIAT+1, false)
	expectC06StreamEnd(t, wire)
	revocations.Set(0, false)
	expiring := actor
	expiring.SessionEXP = time.Now().Add(4 * time.Second).Unix()
	expiry := server.connect(t, ctx, expiring, "", replicaSnapshotFrame(version+2, 0))
	defer expiry.body.Close()
	defer expiry.cancel()
	expectC06StreamEnd(t, expiry)
	if time.Now().Before(time.Unix(expiring.SessionEXP, 0)) {
		t.Fatal("C06 expiry probe closed before the session expired")
	}
	reconnected := server.connect(t, ctx, actor, usecase.Version(version).String(), replicaSnapshotFrame(version+2, 0))
	reconnected.cancel()
	_ = reconnected.body.Close()
	waitForC06Slot(t, ctx, hub, actor, stream.DefaultLimits().PerOwner)
}

func expectC06StreamEnd(t *testing.T, wire c04WireStream) {
	t.Helper()
	if _, err := readC04Frame(wire.buf); !errors.Is(err, io.EOF) {
		t.Fatalf("C06 stream did not close cleanly without another frame: %T", err)
	}
}

func waitForC06Slot(t *testing.T, ctx context.Context, hub *stream.Hub, actor auth.Actor, count int) {
	t.Helper()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		slots := make([]outbound.StreamSubscription, 0, count)
		var err error
		for range count {
			var sub outbound.StreamSubscription
			sub, err = hub.Subscribe(ctx, actor, 0)
			if err != nil {
				break
			}
			slots = append(slots, sub)
		}
		for _, sub := range slots {
			sub.Close()
		}
		if err == nil {
			return
		}
		if !errors.Is(err, outbound.ErrStreamCapacity) {
			t.Fatalf("C06 slot reuse failed: %T", err)
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatalf("C06 could not reclaim %d owner slots", count)
		}
	}
}
