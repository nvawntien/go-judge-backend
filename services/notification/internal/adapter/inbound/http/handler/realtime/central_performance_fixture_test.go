//go:build notification_fixture

// Central owns enrollment, seed, measurement metadata and cleanup checks only.
// Member1 owns runC06OwningRealtimePerformanceFixture and its feature assertions.
package realtime

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/adapter/outbound/stream"
)

const centralC06Deadline = 210 * time.Second
const centralC06HeapBudget = uint64(32 << 20) // Proposed local sentinel; measurement authorization must accept it.

func TestRealtimePerformanceAcceptance(t *testing.T) {
	if runtime.GOOS != "linux" || runtime.Version() != "go1.25.8" {
		t.Fatal("C06 requires the reviewed Linux Go1.25.8 environment")
	}
	source := os.Getenv("NOTIFICATION_TEST_SOURCE")
	if _, err := hex.DecodeString(source); err != nil || len(source) != 40 ||
		os.Getenv("SLICE") != "realtime-performance" || os.Getenv("NOTIFICATION_FIXTURE_ALLOW") != "1" ||
		os.Getenv("NOTIFICATION_C06_MEASUREMENT_ALLOW") != "1" || os.Getenv("NOTIFICATION_RESOURCE_AUTH_REF") == "" ||
		os.Getenv("NOTIFICATION_C06_MEASUREMENT_AUTH_REF") != os.Getenv("NOTIFICATION_RESOURCE_AUTH_REF") {
		t.Fatal("C06 needs separate source-pinned measurement authorization and supervisor enrollment")
	}
	port, err := strconv.Atoi(os.Getenv("NOTIFICATION_TEST_PORT"))
	if err != nil || port < 1 || port > 65535 || os.Getenv("NOTIFICATION_TEST_PASSWORD") == "" {
		t.Fatal("invalid disposable owning-database enrollment")
	}
	t.Logf("C06 process pid=%d", os.Getpid())
	ctx, cancel := context.WithTimeout(context.Background(), centralC06Deadline)
	defer cancel()
	t.Cleanup(cancel)
	setup, finishSetup := context.WithTimeout(ctx, 20*time.Second)
	defer finishSetup()
	cfg, err := pgxpool.ParseConfig("host=127.0.0.1 user=notification_app dbname=notification_db sslmode=disable connect_timeout=2")
	if err != nil {
		t.Fatal("invalid fixed owning fixture configuration")
	}
	cfg.ConnConfig.Port = uint16(port)
	cfg.ConnConfig.Password = os.Getenv("NOTIFICATION_TEST_PASSWORD")
	cfg.MaxConns, cfg.MinConns = 4, 0
	resources := c06FixtureResources{
		AuthorizationRef: os.Getenv("NOTIFICATION_RESOURCE_AUTH_REF"), SourceSHA: source,
		Plan: centralC06Plan(),
	}
	if stream.DefaultLimits().Interval != 2*time.Second || stream.DefaultLimits().PerOwner != 3 {
		t.Fatal("C06 cannot replace the reviewed default polling/tab limits")
	}
	if err := resources.Plan.validate(); err != nil {
		t.Fatal(err)
	}
	for i := range resources.Nodes {
		resources.QueryMeters[i] = new(c06QueryMeter)
		nodeConfig := cfg.Copy()
		nodeConfig.ConnConfig.Tracer = resources.QueryMeters[i]
		pool, err := pgxpool.NewWithConfig(setup, nodeConfig)
		if err != nil {
			t.Fatal("C06 owning pool allocation failed")
		}
		t.Cleanup(func() { cancel(); pool.Close() })
		if err := postgres.VerifySchema(setup, pool); err != nil {
			t.Fatal("C06 schema/runtime role differs")
		}
		var marker string
		if err := pool.QueryRow(setup, "SELECT shobj_description(oid,'pg_database') FROM pg_database WHERE datname=current_database()").Scan(&marker); err != nil || marker != "AstraCode disposable Notification fixture:"+source {
			t.Fatal("C06 database source marker differs")
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal("C06 loopback listener allocation failed")
		}
		t.Cleanup(func() { _ = listener.Close() })
		t.Logf("C06 listener node=%d address=%s", i, listener.Addr().String())
		resources.Nodes[i] = c04ReplicaResource{Pool: pool, Listener: listener}
	}
	centralSeedC06(t, setup, resources)
	finishSetup()
	// 150s load-round ceilings + 35s lifecycle budget + 5s helper margin.
	// Preparation cannot silently shorten the helper below this admitted budget.
	deadline, _ := ctx.Deadline()
	if time.Until(deadline) < 190*time.Second {
		t.Fatal("C06 enrollment exhausted its 20s setup budget")
	}
	memory, err := centralStartC06Memory(ctx)
	if err != nil {
		t.Fatal("C06 process memory observation unavailable")
	}
	t.Cleanup(func() { _ = memory.stop() })
	t.Log("C06 plan owners=2 tabs_per_owner=3 rounds=10 minimum_load_commits=20 expected_samples=60 interval=2s round_timeout=15s wrapper_deadline=210s heap_growth_budget=33554432 race_instrumented=true")
	t.Run("member_performance_assertions", func(t *testing.T) { runC06OwningRealtimePerformanceFixture(t, ctx, resources) })
	report := memory.stop() // Joined sampler, after all member subtest cleanup.
	if report.err != nil {
		t.Error("C06 process memory sampling failed")
	}
	var drain runtime.MemStats
	runtime.ReadMemStats(&drain)
	t.Logf("C06 process_memory heap_baseline=%d heap_peak_sampled=%d heap_drain=%d rss_baseline=%d rss_peak_sampled=%d rss_kernel_hwm=%d sampler_interval=100ms", memory.baselineHeap, report.heap, drain.HeapAlloc, memory.baselineRSS, report.rss, report.hwm)
	// This records process RSS; PostgreSQL's independent cgroup cap is not a Go RSS cap.
	for i, node := range resources.Nodes {
		if node.Pool.Stat().AcquiredConns() != 0 || node.Pool.Stat().TotalConns() != 0 || resources.QueryMeters[i].active.Load() != 0 {
			t.Error("C06 member cleanup left pool/query resources active")
		}
		listener := node.Listener.(*net.TCPListener)
		_ = listener.SetDeadline(time.Now())
		conn, err := listener.Accept()
		if conn != nil {
			_ = conn.Close()
		}
		if !errors.Is(err, net.ErrClosed) {
			t.Error("C06 member cleanup left listener open")
		}
	}
	if ctx.Err() != nil {
		t.Error("C06 wrapper exhausted its full operation deadline")
	}
	t.Log("C06 wrapper_cleanup_checked=true backend_segment_only=true browser_nfr_p05_accepted=false")
}

func centralC06Plan() c06PerformancePlan {
	plan := c06PerformancePlan{TabsPerOwner: 3, Rounds: 10, RoundTimeout: 15 * time.Second, MaxPoolConnections: 4, MaxHeapGrowthBytes: centralC06HeapBudget}
	for i, version := range []int64{100, 1000} {
		owner := c06OwnerSeed{Owner: uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprintf("astracode:c06:owner:%d", i))), Version: version}
		count := 10
		if i == 0 {
			count += 2
		}
		for item := 0; item < count; item++ {
			owner.Items = append(owner.Items, uuid.NewSHA1(uuid.NameSpaceOID, []byte(fmt.Sprintf("astracode:c06:owner:%d:item:%d", i, item))))
		}
		plan.Owners = append(plan.Owners, owner)
	}
	return plan
}

func centralSeedC06(t *testing.T, ctx context.Context, r c06FixtureResources) {
	t.Helper()
	tx, err := r.Nodes[0].Pool.Begin(ctx)
	if err != nil {
		t.Fatal("C06 seed transaction unavailable")
	}
	defer func() { _ = tx.Rollback(ctx) }()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal("C06 synthetic seed rejected")
		}
	}
	now := time.Now().UTC()
	for _, owner := range r.Plan.Owners {
		exec("INSERT INTO recipient_state(recipient_id,version) VALUES($1,$2)", owner.Owner, owner.Version)
		for _, item := range owner.Items {
			event := uuid.NewSHA1(uuid.NameSpaceOID, []byte("astracode:c06:event:"+item.String()))
			review := uuid.NewSHA1(uuid.NameSpaceOID, []byte("astracode:c06:review:"+item.String()))
			decision := uuid.NewSHA1(uuid.NameSpaceOID, []byte("astracode:c06:decision:"+item.String()))
			exec(`INSERT INTO event_receipts(source,event_id,event_type,subject,known_digest,occurred_at,received_at)
VALUES('astracode/problem-service',$1,'astracode.problem.moderation-decided.v1','1',$2,$3,$3)`, event, make([]byte, 32), now)
			exec(`INSERT INTO effect_receipts(source,event_id,recipient_id,effect_kind,target_id)
VALUES('astracode/problem-service',$1,$2,'in_app',$3)`, event, owner.Owner, item)
			exec(`INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,source,event_id,fact_recipient,effect_kind,content_kind,content_id,review_id,decision_id)
VALUES($1,$2,'moderation_approved',$3,$4,$4,'astracode/problem-service',$5,$2,'in_app','problem','1',$6,$7)`, item, owner.Owner, "fixture:"+item.String(), now, event, review, decision)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal("C06 seed commit not confirmed")
	}
}

type centralC06MemoryReport struct {
	heap, rss, hwm uint64
	err            error
}
type centralC06Memory struct {
	baselineHeap, baselineRSS uint64
	cancel                    context.CancelFunc
	done                      chan struct{}
	once                      sync.Once
	report                    centralC06MemoryReport
}

func centralC06ProcMemory() (uint64, uint64, error) {
	data, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0, 0, err
	}
	values := map[string]uint64{}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && (fields[0] == "VmRSS:" || fields[0] == "VmHWM:") {
			if len(fields) != 3 || fields[2] != "kB" {
				return 0, 0, errors.New("invalid process memory units")
			}
			n, err := strconv.ParseUint(fields[1], 10, 64)
			if err != nil || n > ^uint64(0)/1024 {
				return 0, 0, errors.New("invalid process memory value")
			}
			values[fields[0]] = n * 1024
		}
	}
	if values["VmRSS:"] == 0 || values["VmHWM:"] < values["VmRSS:"] {
		return 0, 0, errors.New("missing process RSS evidence")
	}
	return values["VmRSS:"], values["VmHWM:"], nil
}
func centralStartC06Memory(parent context.Context) (*centralC06Memory, error) {
	rss, hwm, err := centralC06ProcMemory()
	if err != nil {
		return nil, err
	}
	var baseline runtime.MemStats
	runtime.ReadMemStats(&baseline)
	ctx, cancel := context.WithCancel(parent)
	m := &centralC06Memory{baselineHeap: baseline.HeapAlloc, baselineRSS: rss, cancel: cancel, done: make(chan struct{}), report: centralC06MemoryReport{heap: baseline.HeapAlloc, rss: rss, hwm: hwm}}
	go func() {
		defer close(m.done)
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				rss, hwm, err := centralC06ProcMemory()
				if err != nil {
					m.report.err = err
					return
				}
				var sample runtime.MemStats
				runtime.ReadMemStats(&sample)
				m.report.heap = max(m.report.heap, sample.HeapAlloc)
				m.report.rss = max(m.report.rss, rss)
				m.report.hwm = max(m.report.hwm, hwm)
			}
		}
	}()
	return m, nil
}
func (m *centralC06Memory) stop() centralC06MemoryReport {
	m.once.Do(func() {
		m.cancel()
		<-m.done
		rss, hwm, err := centralC06ProcMemory()
		if err != nil {
			m.report.err = err
			return
		}
		var sample runtime.MemStats
		runtime.ReadMemStats(&sample)
		m.report.heap = max(m.report.heap, sample.HeapAlloc)
		m.report.rss = max(m.report.rss, rss)
		m.report.hwm = max(m.report.hwm, hwm)
	})
	return m.report
}
