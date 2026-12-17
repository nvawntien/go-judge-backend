package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"go-judge-system/pkg/outbox"
)

func fixture(t *testing.T) (*sql.DB, *Store) {
	t.Helper()
	if os.Getenv("M113_OUTBOX_ALLOW_FIXTURE") != "1" || os.Getenv("M113_OUTBOX_PG_DSN") == "" {
		t.Skip("UNEXECUTED: independent PostgreSQL resource authorization and disposable fixture required")
	}
	cfg, e := pgx.ParseConfig(os.Getenv("M113_OUTBOX_PG_DSN"))
	if e != nil {
		t.Fatal("invalid private fixture configuration")
	}
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(8)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var name, marker string
	if db.QueryRowContext(ctx, `SELECT current_database(),coalesce(shobj_description(oid,'pg_database'),'') FROM pg_database WHERE datname=current_database()`).Scan(&name, &marker) != nil || name != "m113_outbox_fixture" || marker != "M1-13 disposable isolated fixture" {
		db.Close()
		t.Fatal("refusing non-fixture database before any DDL")
	}
	schema := "m113_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, e = db.ExecContext(ctx, `CREATE SCHEMA `+schema); e != nil {
		db.Close()
		t.Fatal("fixture schema creation failed")
	}
	db.Close()
	cfg.RuntimeParams["search_path"] = schema
	db = stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(8)
	t.Cleanup(func() {
		defer db.Close()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if _, e := db.ExecContext(ctx, `DROP SCHEMA `+schema+` CASCADE`); e != nil {
			t.Error("isolated fixture cleanup failed")
		}
	})
	ddl, e := os.ReadFile("testdata/schema.sql")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.ExecContext(ctx, string(ddl)); e != nil {
		t.Fatal("fixture DDL failed")
	}
	s, e := New(db, fixtureRegistry(t, "one"))
	if e != nil {
		t.Fatal(e)
	}
	return db, s
}
func fixtureRegistry(t *testing.T, version string) *outbox.Registry {
	t.Helper()
	var ms []outbox.Mapping
	for _, v := range []string{"v1", "v2"} {
		ms = append(ms, outbox.Mapping{KeyFormat: outbox.OpaqueKey, Producer: "fixture", Kind: "item", Type: "astracode.fixture.item-recorded." + v, Source: "astracode/fixture-service", Destination: "fixture.events", Lane: v, Cohort: v, ValidateData: func(raw json.RawMessage) error {
			if !json.Valid(raw) {
				return outbox.ErrInvalid
			}
			return nil
		}})
	}
	r, e := outbox.NewRegistry(version, ms)
	if e != nil {
		t.Fatal(e)
	}
	return r
}
func input(t *testing.T, r *outbox.Registry, key string, versions ...string) outbox.Prepared {
	t.Helper()
	f := outbox.Fact{ID: uuid.NewString(), EventID: uuid.NewString(), Producer: "fixture", Kind: "item", AggregateKey: key, Source: "astracode/fixture-service", Time: time.Now().UTC()}
	var in []outbox.Input
	for _, v := range versions {
		typ := "astracode.fixture.item-recorded." + v
		b := []byte(fmt.Sprintf(` {"specversion":"1.0","id":%q,"source":%q,"subject":%q,"type":%q,"time":%q,"datacontenttype":"application/json","data":{"synthetic":true},"future_field":1} `, f.EventID, f.Source, key, typ, f.Time.Format(time.RFC3339Nano)))
		in = append(in, outbox.Input{ID: uuid.NewString(), Type: typ, Destination: "fixture.events", Key: key, Lane: v, Payload: b})
	}
	p, e := r.Prepare(f, in)
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func ownTx(db *sql.DB, fn func(*sql.Tx) error) error {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	tx, e := db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = fn(tx); e != nil {
		return e
	}
	return tx.Commit()
}
func enqueue(t *testing.T, db *sql.DB, s *Store, p outbox.Prepared) {
	t.Helper()
	if e := ownTx(db, func(tx *sql.Tx) error { return s.Enqueue(context.Background(), tx, p) }); e != nil {
		t.Fatal(e)
	}
}
func queryCount(t *testing.T, db *sql.DB, q string) int {
	t.Helper()
	var n int
	if e := db.QueryRow(q).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return n
}
func claim(t *testing.T, s *Store, lease time.Duration) outbox.Claim {
	t.Helper()
	cs, e := s.ClaimHeads(context.Background(), 1, "fixture", lease)
	if e != nil || len(cs) != 1 {
		t.Fatal("expected one claim", e, len(cs))
	}
	return cs[0]
}
func TestPostgresAtomicEnqueueAndImmutableBytes(t *testing.T) {
	db, s := fixture(t)
	p := input(t, s.registry, "one", "v1", "v2")
	if s.Enqueue(context.Background(), nil, p) != outbox.ErrInvalid {
		t.Fatal("transaction fallback")
	}
	if e := ownTx(db, func(tx *sql.Tx) error {
		if e := s.Enqueue(context.Background(), tx, p); e != nil {
			return e
		}
		return errors.New("synthetic rollback")
	}); e == nil {
		t.Fatal("rollback not injected")
	}
	if queryCount(t, db, `SELECT count(*) FROM outbox_publications`) != 0 {
		t.Fatal("partial enqueue")
	}
	enqueue(t, db, s, p)
	c := claim(t, s, time.Minute)
	pub, e := s.Preflight(context.Background(), c, time.Second)
	if e != nil {
		t.Fatal(e)
	}
	if pub.Record().Fact.Time.Format(time.RFC3339Nano) != p.Records()[0].Fact.Time.Format(time.RFC3339Nano) {
		t.Fatal("timestamp precision lost")
	}
	orig := map[string]string{}
	for _, v := range p.Records() {
		orig[v.Input.ID] = string(v.Input.Payload)
	}
	if string(pub.Record().Input.Payload) != orig[c.ID] {
		t.Fatal("durable bytes changed")
	}
	if _, e = s.Preflight(context.Background(), c, time.Second); e != outbox.ErrOwnership {
		t.Fatal("duplicate dispatch reservation")
	}
}
func TestPostgresDuplicateAndSiblingFailureRollsBack(t *testing.T) {
	db, s := fixture(t)
	p := input(t, s.registry, "one", "v1")
	enqueue(t, db, s, p)
	r := input(t, s.registry, "one", "v1", "v2").Records()
	in := []outbox.Input{r[0].Input, r[1].Input}
	in[1].ID = p.Records()[0].Input.ID
	bad, e := s.registry.Prepare(r[0].Fact, in)
	if e != nil {
		t.Fatal(e)
	}
	e = ownTx(db, func(tx *sql.Tx) error { return s.Enqueue(context.Background(), tx, bad) })
	if e == nil {
		t.Fatal("duplicate identity accepted")
	}
	if queryCount(t, db, `SELECT count(*) FROM outbox_facts`) != 1 || queryCount(t, db, `SELECT count(*) FROM outbox_publications`) != 1 {
		t.Fatal("sibling/sequence partly committed")
	}
	// Unique fact UUID rejects intentional reuse across different internal fact identities.
	rr := p.Records()[0]
	rr.Fact.ID = uuid.NewString()
	rr.Input.ID = uuid.NewString()
	dup, e := s.registry.Prepare(rr.Fact, []outbox.Input{rr.Input})
	if e != nil {
		t.Fatal(e)
	}
	if ownTx(db, func(tx *sql.Tx) error { return s.Enqueue(context.Background(), tx, dup) }) == nil {
		t.Fatal("event UUID reused")
	}
}
func TestPostgresConcurrentClaims(t *testing.T) {
	db, s := fixture(t)
	for i := 0; i < 16; i++ {
		enqueue(t, db, s, input(t, s.registry, fmt.Sprint(i), "v1"))
	}
	var wg sync.WaitGroup
	out := make(chan []outbox.Claim, 4)
	errs := make(chan error, 4)
	start := make(chan struct{})
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			v, e := s.ClaimHeads(context.Background(), 4, "parallel", time.Minute)
			out <- v
			errs <- e
		}()
	}
	close(start)
	wg.Wait()
	close(out)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	seen := map[string]bool{}
	for cs := range out {
		for _, c := range cs {
			if seen[c.ID] {
				t.Fatal("duplicate current owner")
			}
			seen[c.ID] = true
		}
	}
	if len(seen) != 16 {
		t.Fatal("eligible heads lost", len(seen))
	}
}
func TestPostgresPostLockClockAndStaleOwner(t *testing.T) {
	db, s := fixture(t)
	enqueue(t, db, s, input(t, s.registry, "one", "v1"))
	c := claim(t, s, 150*time.Millisecond)
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if _, e = tx.Exec(`SELECT id FROM outbox_publications WHERE id=$1 FOR UPDATE`, c.ID); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { done <- s.Renew(context.Background(), c, time.Minute) }()
	time.Sleep(200 * time.Millisecond)
	if tx.Commit() != nil {
		t.Fatal("unlock")
	}
	if e = <-done; e != outbox.ErrOwnership {
		t.Fatal("stale transaction-start clock accepted", e)
	}
	next := claim(t, s, time.Minute)
	if e = s.Complete(context.Background(), c, outbox.Ack{}); e != outbox.ErrOwnership {
		t.Fatal("stale token accepted", e)
	}
	if _, e = s.Preflight(context.Background(), next, time.Second); e != nil {
		t.Fatal(e)
	}
}
func TestPostgresOrderedCommitRollbackAndLaneProgress(t *testing.T) {
	db, s := fixture(t)
	p := input(t, s.registry, "one", "v1", "v2")
	tx, e := db.Begin()
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback()
	if e = s.Enqueue(context.Background(), tx, p); e != nil {
		t.Fatal(e)
	}
	other := input(t, s.registry, "one", "v1", "v2")
	done := make(chan error, 1)
	go func() {
		done <- ownTx(db, func(tx *sql.Tx) error { return s.Enqueue(context.Background(), tx, other) })
	}()
	select {
	case e := <-done:
		t.Fatal("later aggregate transaction bypassed stream lock", e)
	case <-time.After(50 * time.Millisecond):
	}
	if e = tx.Commit(); e != nil {
		t.Fatal(e)
	}
	if e = <-done; e != nil {
		t.Fatal(e)
	}
	// Fixture-only corruption before dispatch: quarantine must not erase a reservation.
	if _, e = db.Exec(`UPDATE outbox_publications p SET payload='broken'::bytea FROM outbox_facts f WHERE p.fact_id=f.id AND f.sequence=1 AND p.lane='v1'`); e != nil {
		t.Fatal(e)
	}
	cs, e := s.ClaimHeads(context.Background(), 4, "x", time.Minute)
	if e != nil || len(cs) != 2 {
		t.Fatal("claimed beyond predecessor", e, len(cs))
	}
	for _, c := range cs {
		var lane string
		if e = db.QueryRow(`SELECT lane FROM outbox_publications WHERE id=$1`, c.ID).Scan(&lane); e != nil {
			t.Fatal(e)
		}
		v, e := s.Preflight(context.Background(), c, time.Second)
		if lane == "v1" {
			if !errors.Is(e, outbox.ErrInvalid) {
				t.Fatal("corrupt record dispatched", e)
			}
			if e = s.Quarantine(context.Background(), c); e != nil {
				t.Fatal(e)
			}
		} else {
			if e != nil || v.Record().Sequence != 1 {
				t.Fatal("sequence overtook commit", e)
			}
			if e = s.Complete(context.Background(), c, outbox.Ack{}); e != nil {
				t.Fatal(e)
			}
		}
	}
	cs, e = s.ClaimHeads(context.Background(), 4, "next", time.Minute)
	if e != nil || len(cs) != 1 {
		t.Fatal("sibling lane not independent", e, len(cs))
	}
	v, e := s.Preflight(context.Background(), cs[0], time.Second)
	if e != nil || v.Record().Input.Lane != "v2" || v.Record().Sequence != 2 {
		t.Fatal("failed lane bypassed", e)
	}
}
func TestPostgresMappingEvolutionRequiresDrain(t *testing.T) {
	db, s := fixture(t)
	p := input(t, s.registry, "one", "v1")
	enqueue(t, db, s, p)
	next, _ := New(db, fixtureRegistry(t, "two"))
	if next.AdvanceMapping(context.Background(), "fixture", "item", "one", "one") != outbox.ErrMapping {
		t.Fatal("failed/pending mapping bypass")
	}
	c := claim(t, s, time.Minute)
	if _, e := s.Preflight(context.Background(), c, time.Second); e != nil {
		t.Fatal(e)
	}
	if s.Complete(context.Background(), c, outbox.Ack{}) != nil {
		t.Fatal("complete")
	}
	if e := next.AdvanceMapping(context.Background(), "fixture", "item", "one", "one"); e != nil {
		t.Fatal(e)
	}
	if ownTx(db, func(tx *sql.Tx) error { return s.Enqueue(context.Background(), tx, input(t, s.registry, "one", "v1")) }) != outbox.ErrMapping {
		t.Fatal("old mapping accepted")
	}
	enqueue(t, db, next, input(t, next.registry, "one", "v1"))
	c = claim(t, next, time.Minute)
	v, e := next.Preflight(context.Background(), c, time.Second)
	if e != nil || v.Record().Sequence != 2 {
		t.Fatal("sequence reset", e)
	}
}
func TestPostgresRecoveryAuditAndCorruptRefusal(t *testing.T) {
	db, s := fixture(t)
	p := input(t, s.registry, "one", "v1")
	enqueue(t, db, s, p)
	id := p.Records()[0].Input.ID
	if _, e := db.Exec(`UPDATE outbox_publications SET state='FAILED',disposition='recoverable' WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	action := uuid.NewString()
	var wg sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- s.Requeue(context.Background(), id, 0, action) }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	if queryCount(t, db, `SELECT count(*) FROM outbox_recovery_actions`) != 1 {
		t.Fatal("audit duplicated")
	}
	if s.Requeue(context.Background(), id, 0, uuid.NewString()) != outbox.ErrOwnership {
		t.Fatal("stale recovery accepted")
	}
	if _, e := db.Exec(`UPDATE outbox_publications SET state='FAILED',disposition='recoverable',payload='broken'::bytea WHERE id=$1`, id); e != nil {
		t.Fatal(e)
	}
	if s.Requeue(context.Background(), id, 1, uuid.NewString()) != outbox.ErrInvalid {
		t.Fatal("corruption repaired by requeue")
	}
	if queryCount(t, db, `SELECT count(*) FROM outbox_publications WHERE state='FAILED'`) != 1 {
		t.Fatal("barrier lost")
	}
}
func TestPostgresCountersAndDueTime(t *testing.T) {
	db, s := fixture(t)
	enqueue(t, db, s, input(t, s.registry, "one", "v1"))
	c := claim(t, s, time.Minute)
	if _, e := s.Preflight(context.Background(), c, time.Second); e != nil {
		t.Fatal(e)
	}
	if e := s.Retry(context.Background(), c, time.Hour, outbox.Uncertain); e != nil {
		t.Fatal(e)
	}
	cs, e := s.ClaimHeads(context.Background(), 4, "x", time.Minute)
	if e != nil || len(cs) != 0 {
		t.Fatal("retry not due", e)
	}
	if queryCount(t, db, `SELECT dispatch_count FROM outbox_publications`) != 1 || queryCount(t, db, `SELECT failed_send_count FROM outbox_publications`) != 0 || queryCount(t, db, `SELECT uncertain_count FROM outbox_publications`) != 1 {
		t.Fatal("counter meanings collapsed")
	}
}

func TestPostgresSameVersionDriftAndConcurrentEvolution(t *testing.T) {
	db, s := fixture(t)
	p := input(t, s.registry, "one", "v1")
	enqueue(t, db, s, p)
	ms := []outbox.Mapping{{KeyFormat: outbox.OpaqueKey, Producer: "fixture", Kind: "item", Type: "astracode.fixture.item-recorded.v1", Source: "astracode/fixture-service", Destination: "fixture.events", Lane: "bypass", Cohort: "v1", ValidateData: func(b json.RawMessage) error {
		if !json.Valid(b) {
			return outbox.ErrInvalid
		}
		return nil
	}}}
	drift, e := outbox.NewRegistry("one", ms)
	if e != nil {
		t.Fatal(e)
	}
	ds, _ := New(db, drift)
	for _, key := range []string{"one", "new-stream"} {
		rec := input(t, s.registry, key, "v1").Records()[0]
		rec.Input.Lane = "bypass"
		bad, e := drift.Prepare(rec.Fact, []outbox.Input{rec.Input})
		if e != nil {
			t.Fatal(e)
		}
		if e = ownTx(db, func(tx *sql.Tx) error { return ds.Enqueue(context.Background(), tx, bad) }); e != outbox.ErrMapping {
			t.Fatal("same-version drift bypassed registry", e)
		}
	}
	c := claim(t, s, time.Minute)
	if _, e := s.Preflight(context.Background(), c, time.Second); e != nil {
		t.Fatal(e)
	}
	if e = s.Complete(context.Background(), c, outbox.Ack{}); e != nil {
		t.Fatal(e)
	}
	next, _ := New(db, fixtureRegistry(t, "two"))
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { errs <- next.AdvanceMapping(context.Background(), "fixture", "item", "one", "one") }()
	}
	success, conflict := 0, 0
	for i := 0; i < 2; i++ {
		e := <-errs
		if e == nil {
			success++
		} else if e == outbox.ErrMapping {
			conflict++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal("concurrent mapping evolution was not fenced", success, conflict)
	}
	if e = next.AdvanceMapping(context.Background(), "fixture", "item", "one", "two"); e != outbox.ErrMapping {
		t.Fatal("same version transition allowed", e)
	}
}

func TestPostgresDispatchStateEnforcement(t *testing.T) {
	db, s := fixture(t)
	ctx := context.Background()
	enqueue(t, db, s, input(t, s.registry, "one", "v1"))
	c := claim(t, s, time.Minute)
	if e := s.Complete(ctx, c, outbox.Ack{}); !errors.Is(e, outbox.ErrOwnership) {
		t.Fatal("completed without dispatch", e)
	}
	for _, o := range []outbox.Outcome{outbox.Retryable, outbox.Uncertain} {
		if e := s.Retry(ctx, c, 0, o); !errors.Is(e, outbox.ErrOwnership) {
			t.Fatal("fabricated outcome", o, e)
		}
	}
	if e := s.Release(ctx, c); e != nil {
		t.Fatal(e)
	}
	c = claim(t, s, time.Minute)
	if _, e := s.Preflight(ctx, c, time.Second); e != nil {
		t.Fatal(e)
	}
	for _, ack := range []outbox.Ack{{Partition: -1}, {Offset: -1}} {
		if e := s.Complete(ctx, c, ack); !errors.Is(e, outbox.ErrInvalid) {
			t.Fatal("invalid coordinates accepted", e)
		}
	}
	if e := s.Release(ctx, c); !errors.Is(e, outbox.ErrOwnership) {
		t.Fatal("unresolved reservation released", e)
	}
	if e := s.Retry(ctx, c, 0, outbox.Deferred); !errors.Is(e, outbox.ErrOwnership) {
		t.Fatal("reservation erased as deferred", e)
	}
	if e := s.Quarantine(ctx, c); !errors.Is(e, outbox.ErrOwnership) {
		t.Fatal("reservation erased as quarantine", e)
	}
	if e := s.Retry(ctx, c, 0, outbox.Retryable); e != nil {
		t.Fatal(e)
	}
	if e := s.Retry(ctx, c, 0, outbox.Retryable); !errors.Is(e, outbox.ErrOwnership) {
		t.Fatal("failure counted twice", e)
	}
	if queryCount(t, db, `SELECT failed_send_count FROM outbox_publications`) != 1 || queryCount(t, db, `SELECT uncertain_count FROM outbox_publications`) != 0 {
		t.Fatal("known failure became uncertain")
	}
	next := claim(t, s, time.Minute)
	if e := s.Complete(ctx, next, outbox.Ack{}); !errors.Is(e, outbox.ErrOwnership) {
		t.Fatal("old generation dispatch used", e)
	}
	if _, e := s.Preflight(ctx, next, time.Second); e != nil {
		t.Fatal(e)
	}
	if e := s.Complete(ctx, next, outbox.Ack{Partition: 0, Offset: 0}); e != nil {
		t.Fatal(e)
	}
	if e := s.Complete(ctx, c, outbox.Ack{}); !errors.Is(e, outbox.ErrOwnership) {
		t.Fatal("stale completion", e)
	}
}

func TestPostgresExpiredDispatchUncertaintyExactlyOnce(t *testing.T) {
	db, s := fixture(t)
	ctx := context.Background()
	enqueue(t, db, s, input(t, s.registry, "one", "v1"))
	c := claim(t, s, time.Minute)
	if _, e := s.Preflight(ctx, c, time.Second); e != nil {
		t.Fatal(e)
	}
	// Fixture fault: the acknowledgement state write fails atomically.
	_, e := db.Exec(`CREATE FUNCTION reject_ack() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.state='PUBLISHED' THEN RAISE EXCEPTION 'fixture'; END IF; RETURN NEW; END; $$; CREATE TRIGGER reject_ack BEFORE UPDATE ON outbox_publications FOR EACH ROW EXECUTE FUNCTION reject_ack()`)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.Complete(ctx, c, outbox.Ack{}); !errors.Is(e, outbox.ErrStorage) {
		t.Fatal("ACK write failure not injected", e)
	}
	if _, e = db.Exec(`DROP TRIGGER reject_ack ON outbox_publications; UPDATE outbox_publications SET expires_at=clock_timestamp()-interval '1 second'`); e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	recovered := make(chan outbox.Claim, 8)
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cs, e := s.ClaimHeads(ctx, 1, "recovery", time.Minute)
			errs <- e
			for _, v := range cs {
				recovered <- v
			}
		}()
	}
	wg.Wait()
	close(recovered)
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal(e)
		}
	}
	var current outbox.Claim
	count := 0
	for v := range recovered {
		current = v
		count++
	}
	if count != 1 || queryCount(t, db, `SELECT uncertain_count FROM outbox_publications`) != 1 {
		t.Fatal("recovery not exactly once", count)
	}
	if e = s.Complete(ctx, c, outbox.Ack{}); !errors.Is(e, outbox.ErrOwnership) {
		t.Fatal("stale outcome accepted", e)
	}
	// The recovered claim never dispatches; its expiry must add no uncertainty.
	if _, e = db.Exec(`UPDATE outbox_publications SET expires_at=clock_timestamp()-interval '1 second'`); e != nil {
		t.Fatal(e)
	}
	current = claim(t, s, time.Minute)
	if queryCount(t, db, `SELECT uncertain_count FROM outbox_publications`) != 1 {
		t.Fatal("undispatched claim counted")
	}
	if _, e = s.Preflight(ctx, current, time.Second); e != nil {
		t.Fatal(e)
	}
	if e = s.Retry(ctx, current, 0, outbox.Uncertain); e != nil {
		t.Fatal(e)
	}
	if e = s.Retry(ctx, current, 0, outbox.Uncertain); !errors.Is(e, outbox.ErrOwnership) {
		t.Fatal("outcome duplicated", e)
	}
	_ = claim(t, s, time.Minute)
	if queryCount(t, db, `SELECT uncertain_count FROM outbox_publications`) != 2 || queryCount(t, db, `SELECT failed_send_count FROM outbox_publications`) != 0 {
		t.Fatal("uncertainty/failure conflated")
	}
}
