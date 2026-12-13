package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	digest "go-judge-system/services/problem/internal/domain/reviewdigest"
)

// These tests are actual PostgreSQL implementations, not SQLmock acceptance.
// They are deliberately opt-in and have no runner/provisioning side effects.
// Their fixture-only observer/clock do NOT establish production queue coverage
// or clock conformance: the public constructor remains unavailable.
type reviewDigestSQLFixture struct {
	db      *sql.DB
	config  *pgx.ConnConfig
	clock   *reviewDigestTestClock
	binding digest.Binding
}

func reviewDigestPostgresFixture(t *testing.T) *reviewDigestSQLFixture {
	t.Helper()
	if os.Getenv("ASTRACODE_REVIEW_DIGEST_SQL") != "1" {
		t.Skip("requires separately authorized isolated PostgreSQL fixture and ASTRACODE_REVIEW_DIGEST_SQL=1")
	}
	portNumber, err := strconv.ParseUint(os.Getenv("ASTRACODE_REVIEW_DIGEST_TEST_PGPORT"), 10, 16)
	if err != nil || portNumber < 1024 {
		t.Fatal("explicit unprivileged loopback fixture port required")
	}
	t.Setenv("PGSERVICE", "")
	config, err := pgx.ParseConfig(fmt.Sprintf("host=127.0.0.1 port=%d user=problem_fixture password=problem_fixture dbname=review_digest_test sslmode=disable connect_timeout=2", portNumber))
	if err != nil {
		t.Fatal("cannot construct isolated fixture configuration")
	}
	// Pin every endpoint/credential input and disable service/TLS fallback; no
	// caller-supplied DSN, socket, service or password can select another target.
	config.Host, config.Port = "127.0.0.1", uint16(portNumber)
	config.Database, config.User, config.Password = "review_digest_test", "problem_fixture", "problem_fixture"
	config.TLSConfig, config.Fallbacks = nil, nil
	config.ConnectTimeout = 2 * time.Second
	config.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	config.RuntimeParams = map[string]string{"application_name": "review_digest_fixture", "statement_timeout": "5000", "lock_timeout": "4000"}
	db := sql.OpenDB(stdlib.GetConnector(*config))
	db.SetMaxOpenConns(16)
	t.Cleanup(func() { _ = db.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var database, user, address string
	if err := db.QueryRowContext(ctx, `SELECT current_database(), current_user, host(inet_server_addr())`).Scan(&database, &user, &address); err != nil {
		t.Fatal("isolated fixture identity query failed")
	}
	ip := net.ParseIP(address)
	if database != "review_digest_test" || user != "problem_fixture" || ip == nil || !ip.IsLoopback() {
		t.Fatal("refusing unexpected PostgreSQL fixture identity")
	}
	lock, err := db.Conn(ctx)
	if err != nil {
		t.Fatal("fixture serialization connection unavailable")
	}
	var acquired bool
	if err := lock.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(7900599)`).Scan(&acquired); err != nil || !acquired {
		_ = lock.Close()
		t.Fatal("refusing concurrent use of the isolated digest fixture")
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := lock.ExecContext(cleanupCtx, `SELECT pg_advisory_unlock(7900599)`); err != nil {
			t.Error("fixture serialization lock release failed")
		}
		_ = lock.Close()
	})
	var unknown int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname='public' AND c.relkind IN ('r','p')
 AND c.relname NOT IN ('review_digest_requests','review_digest_fixture_clock','review_digest_fixture_items')`).Scan(&unknown); err != nil || unknown != 0 {
		t.Fatal("refusing nonisolated fixture contents")
	}
	reset := `DROP TABLE IF EXISTS public.review_digest_requests CASCADE;
DROP FUNCTION IF EXISTS public.guard_review_digest_request();
DROP TABLE IF EXISTS public.review_digest_fixture_clock;
DROP TABLE IF EXISTS public.review_digest_fixture_items;
DROP FUNCTION IF EXISTS public.review_digest_fixture_abort();`
	if _, err := db.ExecContext(ctx, reset); err != nil {
		t.Fatal("fixture reset failed")
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, err := db.ExecContext(cleanupCtx, reset); err != nil {
			t.Error("isolated fixture table cleanup failed")
		}
	})
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("fixture source location unavailable")
	}
	candidatePath := filepath.Join(filepath.Dir(file), "../../../../../../../openspec/changes/add-community-submission-lifecycle/contracts/00003_review_digest.sql")
	candidate, err := os.ReadFile(candidatePath)
	if err != nil {
		t.Fatal("candidate SQL unavailable")
	}
	if _, err := db.ExecContext(ctx, string(candidate)); err != nil {
		t.Fatalf("candidate fixture schema failed: %v", err)
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE public.review_digest_fixture_clock (
 singleton boolean PRIMARY KEY DEFAULT true CHECK(singleton), seconds bigint NOT NULL, nanos integer NOT NULL);
 CREATE TABLE public.review_digest_fixture_items (
 id integer PRIMARY KEY, kind text NOT NULL, state text NOT NULL, deleted boolean NOT NULL DEFAULT false,
 current_cycle boolean NOT NULL DEFAULT true, precheck_passed boolean NOT NULL DEFAULT true, decided boolean NOT NULL DEFAULT false,
 author_entitled boolean NOT NULL DEFAULT true, author_active boolean NOT NULL DEFAULT true);`); err != nil {
		t.Fatal("fixture-only queue schema failed")
	}
	binding := reviewDigestTestBinding()
	clock := &reviewDigestTestClock{at: binding.Due.Time().Add(6 * time.Minute)}
	f := &reviewDigestSQLFixture{db: db, config: config, clock: clock, binding: binding}
	f.setDatabaseClock(t, digest.NewInstant(binding.Due.Time().Add(5*time.Minute)))
	return f
}

func (f *reviewDigestSQLFixture) setDatabaseClock(t *testing.T, now digest.Instant) {
	t.Helper()
	if _, err := f.db.Exec(`INSERT INTO public.review_digest_fixture_clock(singleton,seconds,nanos) VALUES(true,$1,$2)
 ON CONFLICT(singleton) DO UPDATE SET seconds=EXCLUDED.seconds,nanos=EXCLUDED.nanos`, now.Seconds, now.Nanos); err != nil {
		t.Fatal("controlled fixture clock update failed")
	}
}

// Retention authority tests derive expiry bounds from the actual database day,
// rather than treating the controlled observation fixture clock as authority.
// The +/-1 day choices guarantee a real future/past expiry without waiting for
// the daily window. Their synthetic queue observations remain fixture-only.
func (f *reviewDigestSQLFixture) recoveryDayFromDatabase(t *testing.T, dayOffset int) {
	t.Helper()
	var now time.Time
	if err := f.db.QueryRow(`SELECT pg_catalog.clock_timestamp()`).Scan(&now); err != nil {
		t.Fatal("real database retention clock unavailable")
	}
	location, err := time.LoadLocation("Asia/Ho_Chi_Minh")
	if err != nil {
		t.Fatal(err)
	}
	local := now.In(location)
	due := time.Date(local.Year(), local.Month(), local.Day()+dayOffset, 9, 0, 0, 0, location)
	f.binding.Due = digest.NewInstant(due)
	f.clock.at = due.Add(6 * time.Minute)
	f.setDatabaseClock(t, digest.NewInstant(due.Add(5*time.Minute)))
}

func (f *reviewDigestSQLFixture) repository(db *sql.DB) *ReviewDigestRepository {
	r := NewReviewDigestRepository(db, f.clock)
	r.nowQuery = `SELECT seconds,nanos FROM public.review_digest_fixture_clock WHERE singleton`
	r.observe = reviewDigestFixtureObserver(0)
	return r
}

// One statement has one PostgreSQL MVCC snapshot even when its aggregates are
// evaluated on opposite sides of a concurrent transaction. Controlled integer
// timestamps allow persistence tests at any wall hour and retain exact nanos.
func reviewDigestFixtureObserver(barrierKey int64) reviewDigestObserver {
	return func(ctx context.Context, tx *sql.Tx, _ digest.Binding) (reviewDigestObservation, error) {
		var result reviewDigestObservation
		query := `/* review_digest_fixture_observe */ WITH barrier AS MATERIALIZED (
 SELECT pg_advisory_xact_lock($1)), sample AS MATERIALIZED (
 SELECT seconds,nanos FROM public.review_digest_fixture_clock CROSS JOIN barrier WHERE singleton), counts AS MATERIALIZED (
 SELECT count(*) FILTER(WHERE kind='problem' AND state IN ('pending','claimed') AND NOT deleted AND current_cycle AND precheck_passed AND NOT decided) AS problems,
 count(*) FILTER(WHERE kind='quiz' AND state IN ('pending','claimed') AND NOT deleted AND current_cycle AND precheck_passed AND NOT decided) AS quizzes
 FROM public.review_digest_fixture_items)
 SELECT sample.seconds,sample.nanos,sample.seconds,sample.nanos,counts.problems,counts.quizzes,pg_current_snapshot()::text
 FROM sample CROSS JOIN counts`
		err := tx.QueryRowContext(ctx, query, barrierKey).Scan(&result.StatementStarted.Seconds, &result.StatementStarted.Nanos,
			&result.ObservedAt.Seconds, &result.ObservedAt.Nanos, &result.ProblemCount, &result.QuizCount, &result.MVCCSnapshot)
		return result, err
	}
}

func reviewDigestSQLCall(t *testing.T, r *ReviewDigestRepository, b digest.Binding) digest.Snapshot {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	snapshot, err := r.GetOrCreate(ctx, b)
	if err != nil {
		t.Fatalf("owning repository call failed: %v", err)
	}
	return snapshot
}

func TestReviewDigestQueueFilteringSQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	if _, err := f.db.Exec(`INSERT INTO public.review_digest_fixture_items(id,kind,state,deleted,current_cycle,precheck_passed,decided,author_entitled,author_active) VALUES
 (1,'problem','pending',false,true,true,false,false,false),
 (2,'problem','claimed',false,true,true,false,true,true),
 (3,'quiz','pending',false,true,true,false,false,false),
 (4,'quiz','claimed',false,true,true,false,true,true),
 (5,'problem','draft',false,true,true,false,true,true),
 (6,'quiz','precheck',false,true,false,false,true,true),
 (7,'problem','pending',true,true,true,false,true,true),
 (8,'quiz','claimed',false,true,true,true,true,true),
 (9,'problem','pending',false,false,true,false,true,true),
 (10,'quiz','pending',false,true,false,false,true,true),
 (11,'problem','approved',false,true,true,true,true,true),
 (12,'quiz','rejected',false,true,true,true,true,true)`); err != nil {
		t.Fatal(err)
	}
	snapshot := reviewDigestSQLCall(t, f.repository(f.db), f.binding)
	if snapshot.ProblemCount != 2 || snapshot.QuizCount != 2 {
		t.Fatalf("wrong lifecycle population: %+v", snapshot)
	}
	// P0-R01: author entitlement/activity changes after admission cannot change
	// waiting membership. This fixture query contains no such author filter.
	if _, err := f.db.Exec(`UPDATE public.review_digest_fixture_items SET author_entitled=false,author_active=false`); err != nil {
		t.Fatal(err)
	}
	fresh := f.binding
	fresh.RequestID = "33333333-3333-4333-8333-333333333333"
	if got := reviewDigestSQLCall(t, f.repository(f.db), fresh); got.ProblemCount != 2 || got.QuizCount != 2 {
		t.Fatal("post-admission author change removed a waiting review")
	}
}

func TestReviewDigestAuthoritativeEmptySQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	got := reviewDigestSQLCall(t, f.repository(f.db), f.binding)
	if got.ProblemCount != 0 || got.QuizCount != 0 || digest.ValidateUUID(got.ID) != nil {
		t.Fatal("complete fixture empty observation invalid")
	}
	// The same actual schema does not authorize the baseline production source.
	b := f.binding
	b.RequestID = "44444444-4444-4444-8444-444444444444"
	r := NewReviewDigestRepository(f.db, f.clock)
	r.nowQuery = `SELECT seconds,nanos FROM public.review_digest_fixture_clock WHERE singleton`
	if got, err := r.GetOrCreate(context.Background(), b); err != digest.ErrUnavailable || got != (digest.Snapshot{}) {
		t.Fatal("snapshot schema implied missing Quiz/queue authority")
	}
}

func reviewDigestWaitForAdvisory(t *testing.T, db *sql.DB, marker string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		var count int
		err := db.QueryRow(`SELECT count(*) FROM pg_stat_activity WHERE datname=current_database() AND pid<>pg_backend_pid()
 AND wait_event_type='Lock' AND wait_event='advisory' AND query LIKE '%' || $1 || '%'`, marker).Scan(&count)
		if err != nil {
			t.Fatal("fixture advisory barrier observation failed")
		}
		if count > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("SQL statement never reached its snapshot barrier")
}

func TestReviewDigestSnapshotConsistencySQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	if _, err := f.db.Exec(`INSERT INTO public.review_digest_fixture_items(id,kind,state) VALUES(1,'problem','pending')`); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	holder, err := f.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	const key int64 = 7900501
	if _, err := holder.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, key); err != nil {
		t.Fatal(err)
	}
	defer holder.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, key)
	r := f.repository(f.db)
	r.observe = reviewDigestFixtureObserver(key)
	type result struct {
		snapshot digest.Snapshot
		err      error
	}
	completed := make(chan result, 1)
	go func() { s, err := r.GetOrCreate(ctx, f.binding); completed <- result{s, err} }()
	reviewDigestWaitForAdvisory(t, f.db, "review_digest_fixture_observe")
	// The reader's statement snapshot is already established. One concurrent
	// owning transaction changes the pair (1,0) -> (0,1).
	if _, err := f.db.ExecContext(ctx, `UPDATE public.review_digest_fixture_items SET kind='quiz' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if _, err := holder.ExecContext(ctx, `SELECT pg_advisory_unlock($1)`, key); err != nil {
		t.Fatal(err)
	}
	got := <-completed
	if got.err != nil || got.snapshot.ProblemCount != 1 || got.snapshot.QuizCount != 0 {
		t.Fatalf("mixed or replaced MVCC observation: %+v %v", got.snapshot, got.err)
	}
	if replay := reviewDigestSQLCall(t, f.repository(f.db), f.binding); replay != got.snapshot {
		t.Fatal("queue transition changed replay")
	}
	var mvcc string
	if err := f.db.QueryRow(`SELECT mvcc_snapshot FROM public.review_digest_requests WHERE request_id=$1`, f.binding.RequestID).Scan(&mvcc); err != nil || mvcc == "" {
		t.Fatal("missing actual SQL snapshot evidence")
	}
}

func TestReviewDigestConcurrentCreationSQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	if _, err := f.db.Exec(`INSERT INTO public.review_digest_fixture_items(id,kind,state) VALUES(1,'quiz','claimed')`); err != nil {
		t.Fatal(err)
	}
	r := f.repository(f.db)
	var observations atomic.Int64
	observe := r.observe
	r.observe = func(ctx context.Context, tx *sql.Tx, b digest.Binding) (reviewDigestObservation, error) {
		observations.Add(1)
		return observe(ctx, tx, b)
	}
	const callers = 8
	snapshots := make(chan digest.Snapshot, callers)
	failures := make(chan error, callers)
	var group sync.WaitGroup
	for i := 0; i < callers; i++ {
		group.Add(1)
		go func() {
			defer group.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			s, err := r.GetOrCreate(ctx, f.binding)
			if err != nil {
				failures <- err
			} else {
				snapshots <- s
			}
		}()
	}
	group.Wait()
	close(snapshots)
	close(failures)
	for err := range failures {
		t.Fatalf("concurrent creator failed: %v", err)
	}
	var first digest.Snapshot
	count := 0
	for snapshot := range snapshots {
		if count == 0 {
			first = snapshot
		}
		if snapshot != first {
			t.Fatal("same request produced competing durable snapshots")
		}
		count++
	}
	if count != callers || observations.Load() != 1 {
		t.Fatalf("callers=%d observations=%d", count, observations.Load())
	}
	var rows int
	if err := f.db.QueryRow(`SELECT count(*) FROM public.review_digest_requests`).Scan(&rows); err != nil || rows != 1 {
		t.Fatal("duplicate durable request")
	}
	// Competing caller bindings for a fresh global identity must not both win.
	left := f.binding
	left.RequestID = "77777777-7777-4777-8777-777777777777"
	right := left
	right.Caller = "spiffe://fixture/competing-notification"
	start := make(chan struct{})
	outcomes := make(chan error, 2)
	for _, binding := range []digest.Binding{left, right} {
		go func(b digest.Binding) {
			<-start
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			_, err := f.repository(f.db).GetOrCreate(ctx, b)
			outcomes <- err
		}(binding)
	}
	close(start)
	winners, conflicts := 0, 0
	for range 2 {
		switch err := <-outcomes; err {
		case nil:
			winners++
		case digest.ErrFailedPrecondition:
			conflicts++
		default:
			t.Fatalf("binding race failed unexpectedly: %v", err)
		}
	}
	if winners != 1 || conflicts != 1 {
		t.Fatal("competing immutable caller bindings both won or both failed")
	}
}

func TestReviewDigestReplaySQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	if _, err := f.db.Exec(`INSERT INTO public.review_digest_fixture_items(id,kind,state) VALUES(1,'problem','pending')`); err != nil {
		t.Fatal(err)
	}
	r := f.repository(f.db)
	first := reviewDigestSQLCall(t, r, f.binding) // Simulate a successful response lost before caller consumption.
	if _, err := f.db.Exec(`UPDATE public.review_digest_fixture_items SET state='approved',decided=true`); err != nil {
		t.Fatal(err)
	}
	r.observe = func(context.Context, *sql.Tx, digest.Binding) (reviewDigestObservation, error) {
		t.Error("immutable replay observed queues again")
		return reviewDigestObservation{}, digest.ErrUnavailable
	}
	if got := reviewDigestSQLCall(t, r, f.binding); got != first {
		t.Fatal("lost-response recovery changed durable evidence")
	}
}

func TestReviewDigestNativePrecisionSQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	stamp := digest.NewInstant(f.binding.Due.Time().Add(5 * time.Minute))
	stamp.Nanos = 123456789
	f.setDatabaseClock(t, stamp)
	first := reviewDigestSQLCall(t, f.repository(f.db), f.binding)
	if first.ObservedAt != stamp {
		t.Fatal("native nanos rounded on insert")
	}
	if got := reviewDigestSQLCall(t, f.repository(f.db), f.binding); got != first {
		t.Fatal("native timestamp or snapshot UUID changed on recovery")
	}
	var observedNanos, statementNanos int32
	if err := f.db.QueryRow(`SELECT observed_nanos,statement_nanos FROM public.review_digest_requests WHERE request_id=$1`, f.binding.RequestID).Scan(&observedNanos, &statementNanos); err != nil || observedNanos != 123456789 || statementNanos != 123456789 {
		t.Fatal("integer timestamp evidence was rounded")
	}
}

// Commit uncertainty is injected only AFTER the real PostgreSQL transaction
// commits. No mocked database state or SQL result substitutes for recovery.
type reviewDigestFaultConnector struct {
	base    driver.Connector
	failAt  int64
	commits atomic.Int64
}

func (c *reviewDigestFaultConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.base.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &reviewDigestFaultConn{Conn: conn, owner: c}, nil
}
func (c *reviewDigestFaultConnector) Driver() driver.Driver { return c.base.Driver() }

type reviewDigestFaultConn struct {
	driver.Conn
	owner *reviewDigestFaultConnector
}

func (c *reviewDigestFaultConn) Begin() (driver.Tx, error) {
	tx, err := c.Conn.Begin()
	if err != nil {
		return nil, err
	}
	return &reviewDigestFaultTx{Tx: tx, owner: c.owner}, nil
}
func (c *reviewDigestFaultConn) BeginTx(ctx context.Context, options driver.TxOptions) (driver.Tx, error) {
	tx, err := c.Conn.(driver.ConnBeginTx).BeginTx(ctx, options)
	if err != nil {
		return nil, err
	}
	return &reviewDigestFaultTx{Tx: tx, owner: c.owner}, nil
}
func (c *reviewDigestFaultConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	return c.Conn.(driver.ExecerContext).ExecContext(ctx, q, args)
}
func (c *reviewDigestFaultConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	return c.Conn.(driver.QueryerContext).QueryContext(ctx, q, args)
}
func (c *reviewDigestFaultConn) Ping(ctx context.Context) error {
	return c.Conn.(driver.Pinger).Ping(ctx)
}
func (c *reviewDigestFaultConn) ResetSession(ctx context.Context) error {
	if resetter, ok := c.Conn.(driver.SessionResetter); ok {
		return resetter.ResetSession(ctx)
	}
	return nil
}
func (c *reviewDigestFaultConn) IsValid() bool {
	if validator, ok := c.Conn.(driver.Validator); ok {
		return validator.IsValid()
	}
	return true
}

type reviewDigestFaultTx struct {
	driver.Tx
	owner *reviewDigestFaultConnector
}

func (tx *reviewDigestFaultTx) Commit() error {
	if err := tx.Tx.Commit(); err != nil {
		return err
	}
	if tx.owner.commits.Add(1) == tx.owner.failAt {
		return errors.New("synthetic response loss after actual fixture COMMIT")
	}
	return nil
}

func TestReviewDigestUncertainCommitSQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	proxy := &reviewDigestFaultConnector{base: stdlib.GetConnector(*f.config), failAt: 2}
	db := sql.OpenDB(proxy)
	defer db.Close()
	r := f.repository(db)
	got, err := r.GetOrCreate(context.Background(), f.binding)
	if err != digest.ErrUnavailable || got != (digest.Snapshot{}) {
		t.Fatal("uncertain commit returned success")
	}
	var id string
	var seconds int64
	var nanos int32
	if err := f.db.QueryRow(`SELECT snapshot_id::text,observed_seconds,observed_nanos FROM public.review_digest_requests WHERE request_id=$1 AND state='ready'`, f.binding.RequestID).Scan(&id, &seconds, &nanos); err != nil {
		t.Fatal("real committed evidence missing")
	}
	r = f.repository(f.db)
	r.observe = func(context.Context, *sql.Tx, digest.Binding) (reviewDigestObservation, error) {
		t.Error("uncertain committed snapshot was replaced")
		return reviewDigestObservation{}, digest.ErrUnavailable
	}
	recovered := reviewDigestSQLCall(t, r, f.binding)
	if recovered.ID != id || recovered.ObservedAt != (digest.Instant{Seconds: seconds, Nanos: nanos}) {
		t.Fatal("primary recovery changed committed identity/time")
	}
}

func TestReviewDigestBindingCommitUncertainSQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	proxy := &reviewDigestFaultConnector{base: stdlib.GetConnector(*f.config), failAt: 1}
	db := sql.OpenDB(proxy)
	defer db.Close()
	r := f.repository(db)
	r.observe = func(context.Context, *sql.Tx, digest.Binding) (reviewDigestObservation, error) {
		t.Error("unresolved binding commit reached queue observation")
		return reviewDigestObservation{}, digest.ErrUnavailable
	}
	if got, err := r.GetOrCreate(context.Background(), f.binding); err != digest.ErrUnavailable || got != (digest.Snapshot{}) {
		t.Fatal("uncertain binding commit returned success")
	}
	var state string
	var id sql.NullString
	if err := f.db.QueryRow(`SELECT state,snapshot_id::text FROM public.review_digest_requests WHERE request_id=$1`, f.binding.RequestID).Scan(&state, &id); err != nil || state != "prepared" || id.Valid {
		t.Fatal("real committed request binding was not recovered as prepared")
	}
	first := reviewDigestSQLCall(t, f.repository(f.db), f.binding)
	if got := reviewDigestSQLCall(t, f.repository(f.db), f.binding); got != first {
		t.Fatal("recovered binding created competing snapshots")
	}
}

func TestReviewDigestStorageOutageSQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	closed := sql.OpenDB(stdlib.GetConnector(*f.config))
	if err := closed.Close(); err != nil {
		t.Fatal("fixture connection close failed")
	}
	if got, err := f.repository(closed).GetOrCreate(context.Background(), f.binding); err != digest.ErrUnavailable || got != (digest.Snapshot{}) {
		t.Fatal("unavailable owning storage became successful zero counts")
	}
	var rows int
	if err := f.db.QueryRow(`SELECT count(*) FROM public.review_digest_requests`).Scan(&rows); err != nil || rows != 0 {
		t.Fatal("closed storage call wrote a request or snapshot")
	}
}

func TestReviewDigestAtomicitySQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	if _, err := f.db.Exec(`CREATE FUNCTION public.review_digest_fixture_abort() RETURNS trigger LANGUAGE plpgsql AS $$
 BEGIN IF NEW.state='ready' THEN RAISE EXCEPTION 'synthetic fixture update abort'; END IF; RETURN NEW; END $$;
 CREATE TRIGGER review_digest_fixture_abort BEFORE UPDATE ON public.review_digest_requests FOR EACH ROW EXECUTE FUNCTION public.review_digest_fixture_abort();`); err != nil {
		t.Fatal(err)
	}
	if got, err := f.repository(f.db).GetOrCreate(context.Background(), f.binding); err != digest.ErrUnavailable || got != (digest.Snapshot{}) {
		t.Fatal("failed observation update returned evidence")
	}
	var state string
	var id sql.NullString
	var count sql.NullInt64
	if err := f.db.QueryRow(`SELECT state,snapshot_id::text,problem_count FROM public.review_digest_requests WHERE request_id=$1`, f.binding.RequestID).Scan(&state, &id, &count); err != nil || state != "prepared" || id.Valid || count.Valid {
		t.Fatal("failed transaction leaked partial snapshot")
	}
	if _, err := f.db.Exec(`DROP TRIGGER review_digest_fixture_abort ON public.review_digest_requests`); err != nil {
		t.Fatal(err)
	}
	reviewDigestSQLCall(t, f.repository(f.db), f.binding)
}

func TestReviewDigestBindingConflictSQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	first := reviewDigestSQLCall(t, f.repository(f.db), f.binding)
	changed := f.binding
	changed.Caller = "spiffe://fixture/other-notification"
	if got, err := f.repository(f.db).GetOrCreate(context.Background(), changed); err != digest.ErrFailedPrecondition || got != (digest.Snapshot{}) {
		t.Fatal("changed caller binding accepted")
	}
	changed = f.binding
	changed.Due.Seconds += 86400
	f.clock.at = f.clock.at.Add(24 * time.Hour)
	f.setDatabaseClock(t, digest.NewInstant(changed.Due.Time().Add(5*time.Minute)))
	if got, err := f.repository(f.db).GetOrCreate(context.Background(), changed); err != digest.ErrFailedPrecondition || got != (digest.Snapshot{}) {
		t.Fatal("same request reused for a changed recovery day")
	}
	var id string
	if err := f.db.QueryRow(`SELECT snapshot_id::text FROM public.review_digest_requests WHERE request_id=$1`, f.binding.RequestID).Scan(&id); err != nil || id != first.ID {
		t.Fatal("binding conflict changed original snapshot")
	}
}

func TestReviewDigestTombstoneSQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	// This is a real database-time expiry, not the controlled count-clock
	// reaching its synthetic cutoff. Early eviction is tested separately below.
	f.recoveryDayFromDatabase(t, -1)
	r := f.repository(f.db)
	first := reviewDigestSQLCall(t, r, f.binding)
	expiry := f.binding.Due.Time().Add(15 * time.Minute)
	f.clock.at = expiry
	f.setDatabaseClock(t, digest.NewInstant(expiry))
	if got, err := r.GetOrCreate(context.Background(), f.binding); err != digest.ErrFailedPrecondition || got != (digest.Snapshot{}) {
		t.Fatal("replayed at exclusive cutoff")
	}
	if err := r.EvictExpired(context.Background(), f.binding.RequestID); err != nil {
		t.Fatal(err)
	}
	var state, id string
	var p, q sql.NullInt64
	if err := f.db.QueryRow(`SELECT state,snapshot_id::text,problem_count,quiz_count FROM public.review_digest_requests WHERE request_id=$1`, f.binding.RequestID).Scan(&state, &id, &p, &q); err != nil || state != "evicted" || id != first.ID || p.Valid || q.Valid {
		t.Fatal("eviction lost request identity or retained counts")
	}
	changed := f.binding
	changed.Due.Seconds += 86400
	f.clock.at = changed.Due.Time().Add(5 * time.Minute)
	f.setDatabaseClock(t, digest.NewInstant(f.clock.at))
	if _, err := r.GetOrCreate(context.Background(), changed); err != digest.ErrFailedPrecondition {
		t.Fatal("tombstone allowed a new-day replacement")
	}
	for _, q := range []string{`DELETE FROM public.review_digest_requests`, `TRUNCATE public.review_digest_requests`, `UPDATE public.review_digest_requests SET state='prepared'`, `UPDATE public.review_digest_requests SET caller='spiffe://fixture/rebound'`} {
		if _, err := f.db.Exec(q); err == nil {
			t.Fatal("tombstone identity mutation succeeded")
		}
	}
}

func TestReviewDigestRetentionDatabaseAuthoritySQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	f.recoveryDayFromDatabase(t, 1)
	r := f.repository(f.db)
	expiry := digest.NewInstant(f.binding.Due.Time().Add(15 * time.Minute))
	if err := r.bind(context.Background(), f.binding, expiry); err != nil {
		t.Fatal(err)
	}
	// The UPDATE is a permitted writer path, so the database itself must deny
	// premature prepared eviction even if the repository is bypassed entirely.
	if _, err := f.db.Exec(`UPDATE public.review_digest_requests SET state='evicted' WHERE request_id=$1`, f.binding.RequestID); err == nil {
		t.Fatal("direct SQL evicted a prepared request before real database expiry")
	}
	if _, err := f.db.Exec(`UPDATE public.review_digest_requests SET state='evicted',due_seconds=due_seconds-86400,expires_seconds=expires_seconds-86400 WHERE request_id=$1`, f.binding.RequestID); err == nil {
		t.Fatal("writer shortened immutable recovery window to authorize eviction")
	}
	first := reviewDigestSQLCall(t, r, f.binding)
	if _, err := f.db.Exec(`UPDATE public.review_digest_requests SET state='evicted',problem_count=NULL,quiz_count=NULL WHERE request_id=$1`, f.binding.RequestID); err == nil {
		t.Fatal("direct SQL evicted ready evidence before real database expiry")
	}
	// Advancing every fixture-controlled clock beyond expiry must not authorize
	// retention: EvictExpired reads the fixed real database query and the trigger
	// independently uses pg_catalog.clock_timestamp(). No production bypass/GUC.
	f.clock.at = expiry.Time().Add(24 * time.Hour)
	f.setDatabaseClock(t, digest.NewInstant(f.clock.at))
	if err := r.EvictExpired(context.Background(), f.binding.RequestID); err != digest.ErrFailedPrecondition {
		t.Fatalf("fixture clock overrode real database retention authority: %v", err)
	}
	var state, id string
	var count int64
	if err := f.db.QueryRow(`SELECT state,snapshot_id::text,problem_count FROM public.review_digest_requests WHERE request_id=$1`, f.binding.RequestID).Scan(&state, &id, &count); err != nil || state != "ready" || id != first.ID || count != first.ProblemCount {
		t.Fatal("rejected premature eviction changed immutable evidence")
	}
	if _, err := f.db.Exec(`TRUNCATE public.review_digest_requests`); err == nil {
		t.Fatal("TRUNCATE erased reserved request identities")
	}
}

func TestReviewDigestPreparedEvictionCannotFabricateEvidenceSQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	f.recoveryDayFromDatabase(t, -1)
	r := f.repository(f.db)
	expiry := digest.NewInstant(f.binding.Due.Time().Add(15 * time.Minute))
	if err := r.bind(context.Background(), f.binding, expiry); err != nil {
		t.Fatal(err)
	}
	for _, fabricated := range []string{
		`UPDATE public.review_digest_requests SET state='evicted',snapshot_id='88888888-8888-4888-8888-888888888888' WHERE request_id=$1`,
		`UPDATE public.review_digest_requests SET state='evicted',snapshot_id='88888888-8888-4888-8888-888888888888',statement_seconds=due_seconds,statement_nanos=1,observed_seconds=due_seconds,observed_nanos=1,mvcc_snapshot='100:101:' WHERE request_id=$1`,
	} {
		if _, err := f.db.Exec(fabricated, f.binding.RequestID); err == nil {
			t.Fatal("prepared-to-evicted transition fabricated snapshot history")
		}
	}
	var state string
	var id, mvcc sql.NullString
	var observed sql.NullInt64
	if err := f.db.QueryRow(`SELECT state,snapshot_id::text,observed_seconds,mvcc_snapshot FROM public.review_digest_requests WHERE request_id=$1`, f.binding.RequestID).Scan(&state, &id, &observed, &mvcc); err != nil || state != "prepared" || id.Valid || observed.Valid || mvcc.Valid {
		t.Fatal("fabricated evidence survived a rejected eviction")
	}
	if err := r.EvictExpired(context.Background(), f.binding.RequestID); err != nil {
		t.Fatal(err)
	}
	if err := f.db.QueryRow(`SELECT state,snapshot_id::text,observed_seconds,mvcc_snapshot FROM public.review_digest_requests WHERE request_id=$1`, f.binding.RequestID).Scan(&state, &id, &observed, &mvcc); err != nil || state != "evicted" || id.Valid || observed.Valid || mvcc.Valid {
		t.Fatal("legitimate prepared tombstone acquired fabricated evidence")
	}
	for _, mutation := range []string{`UPDATE public.review_digest_requests SET state='ready'`, `DELETE FROM public.review_digest_requests`, `TRUNCATE public.review_digest_requests`} {
		if _, err := f.db.Exec(mutation); err == nil {
			t.Fatal("prepared tombstone was rewritten or removed")
		}
	}
}

func TestReviewDigestImmutableEvidenceSQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	first := reviewDigestSQLCall(t, f.repository(f.db), f.binding)
	for _, query := range []string{`UPDATE public.review_digest_requests SET problem_count=1`, `UPDATE public.review_digest_requests SET observed_nanos=1`, `UPDATE public.review_digest_requests SET purpose='other'`, `UPDATE public.review_digest_requests SET due_seconds=due_seconds+86400,expires_seconds=expires_seconds+86400`, `DELETE FROM public.review_digest_requests`, `TRUNCATE public.review_digest_requests`} {
		if _, err := f.db.Exec(query); err == nil {
			t.Fatal("immutable binding/evidence mutation succeeded")
		}
	}
	if got := reviewDigestSQLCall(t, f.repository(f.db), f.binding); got != first {
		t.Fatal("rejected mutation changed snapshot")
	}
}

func TestReviewDigestDatabaseClockDisagreementSQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	for _, at := range []time.Time{f.binding.Due.Time().Add(-time.Nanosecond), f.binding.Due.Time().Add(15 * time.Minute), f.binding.Due.Time().Add(24 * time.Hour)} {
		f.setDatabaseClock(t, digest.NewInstant(at))
		if got, err := f.repository(f.db).GetOrCreate(context.Background(), f.binding); err != digest.ErrFailedPrecondition || got != (digest.Snapshot{}) {
			t.Fatal("database/application recovery-window disagreement accepted")
		}
	}
}

func TestReviewDigestStatementTimingSQL(t *testing.T) {
	f := reviewDigestPostgresFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	holder, err := f.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Close()
	const key int64 = 7900502
	if _, err := holder.ExecContext(ctx, `SELECT pg_advisory_lock($1)`, key); err != nil {
		t.Fatal(err)
	}
	defer holder.ExecContext(context.Background(), `SELECT pg_advisory_unlock($1)`, key)
	type result struct {
		o   reviewDigestObservation
		err error
	}
	completed := make(chan result, 1)
	go func() {
		var o reviewDigestObservation
		err := f.db.QueryRowContext(ctx, `/* review_digest_fixture_real_timing */ WITH barrier AS MATERIALIZED(SELECT pg_advisory_xact_lock($1)),
 sample AS MATERIALIZED(SELECT statement_timestamp() started,clock_timestamp() observed FROM barrier)
 SELECT floor(extract(epoch FROM started))::bigint,((extract(epoch FROM started)-floor(extract(epoch FROM started)))*1000000000)::integer,
 floor(extract(epoch FROM observed))::bigint,((extract(epoch FROM observed)-floor(extract(epoch FROM observed)))*1000000000)::integer,
 pg_current_snapshot()::text FROM sample`, key).Scan(&o.StatementStarted.Seconds, &o.StatementStarted.Nanos, &o.ObservedAt.Seconds, &o.ObservedAt.Nanos, &o.MVCCSnapshot)
		completed <- result{o, err}
	}()
	reviewDigestWaitForAdvisory(t, f.db, "review_digest_fixture_real_timing")
	var boundary time.Time
	if err := f.db.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&boundary); err != nil {
		t.Fatal(err)
	}
	if _, err := holder.ExecContext(ctx, `SELECT pg_advisory_unlock($1)`, key); err != nil {
		t.Fatal(err)
	}
	got := <-completed
	if got.err != nil {
		t.Fatal(got.err)
	}
	cut := digest.NewInstant(boundary)
	if got.o.StatementStarted.Compare(cut) >= 0 || got.o.ObservedAt.Compare(cut) < 0 {
		t.Fatal("real SQL barrier did not straddle timestamp boundary")
	}
	// A test boundary inside the real statement delay models opening09:00 or
	// closing09:15 without waiting for wall time. These are actual SQL times;
	// this direct validator test is not a claim of runtime clock conformance.
	opening := f.binding
	opening.Due = cut
	if err := validateReviewDigestObservation(opening, digest.NewInstant(boundary.Add(15*time.Minute)), got.o); err != digest.ErrFailedPrecondition {
		t.Fatal("prewindow SQL snapshot was relabeled by a later observed timestamp")
	}
	closing := f.binding
	closing.Due = digest.NewInstant(got.o.StatementStarted.Time().Add(-time.Minute))
	if err := validateReviewDigestObservation(closing, cut, got.o); err != digest.ErrFailedPrecondition {
		t.Fatal("SQL observation at/after exclusive cutoff accepted")
	}
}

// Compile-time checks preserve the real driver's transaction/context paths in
// the uncertainty proxy. All SQL execution is still behind the opt-in guard.
var (
	_ driver.Connector      = (*reviewDigestFaultConnector)(nil)
	_ driver.ConnBeginTx    = (*reviewDigestFaultConn)(nil)
	_ driver.ExecerContext  = (*reviewDigestFaultConn)(nil)
	_ driver.QueryerContext = (*reviewDigestFaultConn)(nil)
)
