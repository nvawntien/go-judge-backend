//go:build notification_fixture

// Central owns resource enrollment only. The feature helper remains Member1-owned.
// This file is compiled by SLICE=realtime on the owning branch, never as a substitute
// for absent feature source or as an automatically executed ordinary unit test.
package realtime

import (
	"context"
	"errors"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
)

func TestRealtimeReplicaAcceptance(t *testing.T) {
	port, err := strconv.Atoi(os.Getenv("NOTIFICATION_TEST_PORT"))
	if err != nil || port < 1 || port > 65535 || os.Getenv("NOTIFICATION_FIXTURE_ALLOW") != "1" ||
		os.Getenv("NOTIFICATION_RESOURCE_AUTH_REF") == "" || os.Getenv("NOTIFICATION_TEST_PASSWORD") == "" {
		t.Fatal("central owning-fixture enrollment required; no arbitrary database or skipped acceptance")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	config, err := pgxpool.ParseConfig("host=127.0.0.1 user=notification_app dbname=notification_db sslmode=disable connect_timeout=2")
	if err != nil {
		t.Fatal("invalid fixed owning-fixture configuration")
	}
	config.ConnConfig.Port = uint16(port)
	config.ConnConfig.Password = os.Getenv("NOTIFICATION_TEST_PASSWORD")
	config.MaxConns = 4
	config.MinConns = 0
	resources := c04FixtureResources{
		AuthorizationRef: os.Getenv("NOTIFICATION_RESOURCE_AUTH_REF"),
		SourceSHA:        os.Getenv("NOTIFICATION_TEST_SOURCE"),
		Seed:             c04FixtureSeed{Owner: uuid.New(), Other: uuid.New(), OtherItem: uuid.New()},
	}
	for i := range resources.Seed.OwnerItems {
		resources.Seed.OwnerItems[i] = uuid.New()
	}
	for i := range resources.Nodes {
		pool, err := pgxpool.NewWithConfig(ctx, config.Copy())
		if err != nil {
			t.Fatal("could not create isolated owning pool")
		}
		t.Cleanup(pool.Close)
		if err := postgres.VerifySchema(ctx, pool); err != nil {
			t.Fatal("owning schema/runtime privileges differ")
		}
		var marker string
		if err := pool.QueryRow(ctx, "SELECT shobj_description(oid,'pg_database') FROM pg_database WHERE datname=current_database()").Scan(&marker); err != nil ||
			marker != "AstraCode disposable Notification fixture:"+resources.SourceSHA {
			t.Fatal("not the source-enrolled disposable database")
		}
		listener, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal("could not allocate fixture loopback listener")
		}
		t.Cleanup(func() { _ = listener.Close() })
		resources.Nodes[i] = c04ReplicaResource{Pool: pool, Listener: listener}
	}
	centralSeedRealtime(t, ctx, resources)
	t.Run("member_feature_assertions", func(t *testing.T) { runC04OwningReplicaFixture(t, ctx, resources) })
	// Verify transferred resources after the member helper's subtest cleanup.
	for _, node := range resources.Nodes {
		if node.Pool.Stat().TotalConns() != 0 {
			t.Error("feature left owning pool connections open")
		}
		listener := node.Listener.(*net.TCPListener)
		_ = listener.SetDeadline(time.Now())
		conn, err := listener.Accept()
		if conn != nil {
			_ = conn.Close()
		}
		if !errors.Is(err, net.ErrClosed) {
			t.Error("feature left its loopback listener open")
		}
	}
}

func centralSeedRealtime(t *testing.T, ctx context.Context, resources c04FixtureResources) {
	t.Helper()
	tx, err := resources.Nodes[0].Pool.Begin(ctx)
	if err != nil {
		t.Fatal("owning seed transaction unavailable")
	}
	defer func() { _ = tx.Rollback(ctx) }()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql, args...); err != nil {
			t.Fatal("synthetic owning seed rejected")
		}
	}
	seed := resources.Seed
	exec("INSERT INTO recipient_state(recipient_id,version) VALUES($1,1),($2,1)", seed.Owner, seed.Other)
	now := time.Now().UTC()
	for i, id := range append(seed.OwnerItems[:], seed.OtherItem) {
		owner := seed.Owner
		if i == len(seed.OwnerItems) {
			owner = seed.Other
		}
		event := uuid.New()
		exec(`INSERT INTO event_receipts(source,event_id,event_type,subject,known_digest,occurred_at,received_at)
 VALUES('astracode/problem-service',$1,'astracode.problem.moderation-decided.v1','1',$2,$3,$3)`, event, make([]byte, 32), now)
		exec(`INSERT INTO effect_receipts(source,event_id,recipient_id,effect_kind,target_id)
 VALUES('astracode/problem-service',$1,$2,'in_app',$3)`, event, owner, id)
		exec(`INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,source,event_id,fact_recipient,effect_kind,content_kind,content_id,review_id,decision_id)
 VALUES($1,$2,'moderation_approved',$3,$4,$4,'astracode/problem-service',$5,$2,'in_app','problem','1',$6,$7)`,
			id, owner, "fixture:"+id.String(), now, event, uuid.New(), uuid.New())
	}
	// A synthetic fixed batch; no scheduler, actual 09:00 wait, or source server.
	day := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	due := day.Add(2 * time.Hour)
	digest := uuid.New()
	exec(`INSERT INTO digest_batches(batch_date,due_at,cutoff_at,problem_snapshot,directory_snapshot,problem_count,quiz_count,status)
 VALUES($1,$2,$3,$4,$5,1,0,'snapshots_complete')`, day, due, due.Add(15*time.Minute), uuid.New(), uuid.New())
	exec(`INSERT INTO digest_recipients(batch_date,recipient_id,inbox_id,status) VALUES($1,$2,$3,'committed')`, day, seed.Owner, digest)
	exec(`INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,batch_date,digest_recipient,problem_count,quiz_count)
 VALUES($1,$2,'moderator_digest',$3,$4,$4,$5,$2,1,0)`, digest, seed.Owner, "fixture:"+digest.String(), now, day)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal("synthetic owning seed commit not confirmed")
	}
}
