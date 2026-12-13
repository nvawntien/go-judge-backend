package postgres

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"go-judge-system/services/notification/internal/adapter/outbound/stream"
	"go-judge-system/services/notification/internal/application/port/outbound"
	realtime "go-judge-system/services/notification/internal/application/usecase/realtime"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

// Central must select these tests in an approved owning fixture. The existing
// invariant helper validates the loopback connection and exact-source DB marker.
func revisionLivePool(t *testing.T) (context.Context, *pgxpool.Pool) {
	t.Helper()
	if os.Getenv("NOTIFICATION_TEST_PORT") == "" {
		t.Skip("central Realtime PostgreSQL fixture enrollment required")
	}
	source := os.Getenv("NOTIFICATION_TEST_SOURCE")
	if _, err := hex.DecodeString(source); err != nil || len(source) != 40 ||
		os.Getenv("SLICE") != "realtime" || strings.TrimSpace(os.Getenv("NOTIFICATION_RESOURCE_AUTH_REF")) == "" {
		t.Fatal("Realtime PostgreSQL fixture requires the selected slice, exact source and resource approval")
	}
	ctx, pool := invariantPool(t, false)
	if err := VerifySchema(ctx, pool); err != nil {
		t.Fatal("Realtime owning schema or runtime role did not match")
	}
	t.Cleanup(func() {
		if acquired := pool.Stat().AcquiredConns(); acquired != 0 {
			t.Errorf("Realtime fixture retained %d PostgreSQL connections", acquired)
		}
	})
	return ctx, pool
}

func seedRevisionLiveOwner(t *testing.T, ctx context.Context, pool *pgxpool.Pool, owner uuid.UUID,
	version int64, items int, digest bool,
) []uuid.UUID {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("could not begin revision seed: %T", err)
	}
	defer rollback(tx)
	if _, err := tx.Exec(ctx, "INSERT INTO recipient_state(recipient_id, version) VALUES ($1, $2)", owner, version); err != nil {
		t.Fatalf("could not seed owner revision: %T", err)
	}
	ids := make([]uuid.UUID, items)
	for i := range ids {
		event := uuid.New()
		ids[i] = uuid.New()
		addFact(ctx, t, tx, event)
		addFactInbox(ctx, t, tx, owner, event, ids[i])
	}
	if digest {
		// This dedicated date is stable across runs; its recipients and items
		// remain unique in the disposable database.
		const day = "2000-01-31"
		if _, err := tx.Exec(ctx, "INSERT INTO digest_batches(batch_date,due_at,cutoff_at,problem_snapshot,directory_snapshot,problem_count,quiz_count,status) VALUES($1::date,'2000-01-31T02:00:00Z','2000-01-31T02:15:00Z',$2,$3,1,0,'snapshots_complete') ON CONFLICT (batch_date) DO NOTHING", day, uuid.New(), uuid.New()); err != nil {
			t.Fatalf("could not seed digest batch: %T", err)
		}
		inbox := uuid.New()
		if _, err := tx.Exec(ctx, "INSERT INTO digest_recipients VALUES($1::date,$2,$3,'committed')", day, owner, inbox); err != nil {
			t.Fatalf("could not seed digest recipient: %T", err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,batch_date,digest_recipient,problem_count,quiz_count) VALUES($1,$2,'moderator_digest',$3,now(),now(),$4::date,$2,1,0)", inbox, owner, inbox.String(), day); err != nil {
			t.Fatalf("could not seed digest inbox item: %T", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("could not commit revision seed: %T", err)
	}
	return ids
}

// Stage the owning read transition and all corresponding revision increments
// in one genuine PostgreSQL transaction. The caller commits or rolls it back.
func stageRevisionLiveRead(t *testing.T, ctx context.Context, pool *pgxpool.Pool,
	owner uuid.UUID, before int64, ids ...uuid.UUID,
) pgx.Tx {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("could not begin writer transaction: %T", err)
	}
	t.Cleanup(func() { rollback(tx) })
	var locked int64
	if err := tx.QueryRow(ctx, "SELECT version FROM recipient_state WHERE recipient_id=$1 FOR UPDATE", owner).Scan(&locked); err != nil || locked != before {
		t.Fatalf("writer version = %d, want %d, SQL error %T", locked, before, err)
	}
	for _, id := range ids {
		tag, err := tx.Exec(ctx, "UPDATE inbox_items SET read_at=clock_timestamp() WHERE recipient_id=$1 AND id=$2 AND read_at IS NULL", owner, id)
		if err != nil || tag.RowsAffected() != 1 {
			t.Fatalf("writer did not stage exactly one unread item: %T", err)
		}
	}
	var version int64
	err = tx.QueryRow(ctx, "UPDATE recipient_state SET version=version+$2 WHERE recipient_id=$1 RETURNING version", owner, int64(len(ids))).Scan(&version)
	if err != nil || version != before+int64(len(ids)) {
		t.Fatalf("writer did not stage expected revision: %T", err)
	}
	return tx
}

type revisionLiveBegin struct {
	*pgxpool.Pool
	beforeRead func(context.Context, pgx.Tx) error
}

func (d revisionLiveBegin) BeginTx(ctx context.Context, options pgx.TxOptions) (pgx.Tx, error) {
	tx, err := d.Pool.BeginTx(ctx, options)
	if err != nil {
		return nil, err
	}
	if err := d.beforeRead(ctx, tx); err != nil {
		rollback(tx)
		return nil, err
	}
	return tx, nil
}

func requireRevisionLiveSnapshot(t *testing.T, ctx context.Context, r *RevisionReader, actor auth.Actor, want entity.Snapshot) {
	t.Helper()
	got, err := r.Snapshot(ctx, actor)
	if err != nil || got.Version != want.Version || got.UnreadCount != want.UnreadCount || len(got.Items) != 0 {
		t.Fatalf("snapshot = %+v, %v; want %+v", got, err, want)
	}
}

func TestRevisionLiveSnapshotIsolation(t *testing.T) {
	ctx, readerPool := revisionLivePool(t)
	_, writerPool := revisionLivePool(t)
	actor := testkit.Actor()
	actor.UserID = uuid.New()
	item := seedRevisionLiveOwner(t, ctx, writerPool, actor.UserID, 10, 1, false)[0]
	staged := stageRevisionLiveRead(t, ctx, writerPool, actor.UserID, 10, item)
	current := NewRevisionReader(readerPool)
	requireRevisionLiveSnapshot(t, ctx, current, actor, entity.Snapshot{Version: 10, UnreadCount: 1})

	var pinned bool
	wrapped := newRevisionReader(revisionLiveBegin{Pool: readerPool, beforeRead: func(ctx context.Context, tx pgx.Tx) error {
		var version int64
		var isolation, readOnly string
		// This row read establishes the real MVCC view before the other pool
		// commits. The production reader then queries within this same pgx.Tx.
		err := tx.QueryRow(ctx, "SELECT version, current_setting('transaction_isolation'), current_setting('transaction_read_only') FROM recipient_state WHERE recipient_id=$1", actor.UserID).Scan(&version, &isolation, &readOnly)
		if err != nil {
			return err
		}
		if version != 10 || isolation != "repeatable read" || readOnly != "on" {
			return fmt.Errorf("unexpected pinned snapshot: %d, %s, %s", version, isolation, readOnly)
		}
		pinned = true
		return staged.Commit(ctx)
	}})
	requireRevisionLiveSnapshot(t, ctx, wrapped, actor, entity.Snapshot{Version: 10, UnreadCount: 1})
	if !pinned {
		t.Fatal("the production snapshot did not enter the pinned transaction")
	}
	requireRevisionLiveSnapshot(t, ctx, current, actor, entity.Snapshot{Version: 11, UnreadCount: 0})
}

type revisionLivePoll struct {
	sequence   uint64
	ownerCount int
	versions   map[uuid.UUID]int64
}

type revisionLivePollReader struct {
	*RevisionReader
	sequence atomic.Uint64
	samples  chan revisionLivePoll
}

func (r *revisionLivePollReader) Versions(ctx context.Context, owners []uuid.UUID) (map[uuid.UUID]int64, error) {
	seq := r.sequence.Add(1)
	versions, err := r.RevisionReader.Versions(ctx, owners)
	if err == nil {
		select {
		case r.samples <- revisionLivePoll{seq, len(owners), versions}:
		default:
		}
	}
	return versions, err
}

func (r *revisionLivePollReader) requirePolled(t *testing.T, ctx context.Context, want map[uuid.UUID]int64) {
	t.Helper()
	barrier := r.sequence.Load()
	var prior revisionLivePoll
	for {
		select {
		case poll := <-r.samples:
			if poll.sequence <= barrier {
				continue
			}
			// The two active owners fit one batch. On the next cycle the
			// hub has already published the preceding genuine read.
			if prior.sequence > barrier && poll.sequence == prior.sequence+1 && prior.ownerCount == len(want) && poll.ownerCount == len(want) && maps.Equal(prior.versions, want) && maps.Equal(poll.versions, want) {
				return
			}
			prior = poll
		case <-ctx.Done():
			t.Fatal("poll did not return the expected committed revisions")
		}
	}
}

func TestRevisionLiveCommittedPolling(t *testing.T) {
	ctx, readerPool := revisionLivePool(t)
	_, writerPool := revisionLivePool(t)
	actor := testkit.Actor()
	actor.UserID = uuid.New()
	foreign := actor
	foreign.UserID = uuid.New()
	ids := seedRevisionLiveOwner(t, ctx, writerPool, actor.UserID, 10, 4, false)
	seedRevisionLiveOwner(t, ctx, writerPool, foreign.UserID, 100, 1, false)
	clock := testkit.NewClock(time.Unix(200, 0))
	reader := &revisionLivePollReader{RevisionReader: NewRevisionReader(readerPool), samples: make(chan revisionLivePoll, 32)}
	limits := stream.DefaultLimits()
	limits.Interval, limits.PerOwner, limits.Connections = 500*time.Millisecond, 2, 3
	hub, err := stream.NewHub(reader, clock, new(testkit.Revocations), limits)
	if err != nil {
		t.Fatal(err)
	}
	pollContext, stop := context.WithCancel(ctx)
	ended := make(chan error, 1)
	go func() { ended <- hub.Run(pollContext) }()
	t.Cleanup(func() {
		stop()
		select {
		case err := <-ended:
			if !errors.Is(err, context.Canceled) {
				t.Errorf("hub shutdown = %v", err)
			}
		case <-time.After(3 * time.Second):
			t.Error("hub did not join its polling worker")
		}
	})

	first, err := hub.Subscribe(ctx, actor, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := hub.Subscribe(ctx, actor, 10)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	if extra, err := hub.Subscribe(ctx, actor, 10); !errors.Is(err, outbound.ErrStreamCapacity) {
		if extra != nil {
			extra.Close()
		}
		t.Fatalf("owner cap = %v, want capacity error", err)
	}
	other, err := hub.Subscribe(ctx, foreign, 100)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	thirdOwner := actor
	thirdOwner.UserID = uuid.New()
	if extra, err := hub.Subscribe(ctx, thirdOwner, 0); !errors.Is(err, outbound.ErrStreamCapacity) {
		if extra != nil {
			extra.Close()
		}
		t.Fatalf("replica cap = %v, want capacity error", err)
	}

	want := map[uuid.UUID]int64{actor.UserID: 10, foreign.UserID: 100}
	staged := stageRevisionLiveRead(t, ctx, writerPool, actor.UserID, 10, ids[0])
	reader.requirePolled(t, ctx, want)
	if err := staged.Rollback(ctx); err != nil {
		t.Fatalf("staged transaction rollback failed: %T", err)
	}
	reader.requirePolled(t, ctx, want)
	requireRevisionLiveSnapshot(t, ctx, reader.RevisionReader, actor, entity.Snapshot{Version: 10, UnreadCount: 4})
	// Drain by deadline before another commit can overwrite a phantom signal.
	quietRevisionLive(t, ctx, first, limits.Interval)
	quietRevisionLive(t, ctx, second, limits.Interval)

	// A two-step commit makes a rolled-back version distinguishable from the
	// first valid SSE invalidation that the hub offers to the handler.
	if err := stageRevisionLiveRead(t, ctx, writerPool, actor.UserID, 10, ids[:2]...).Commit(ctx); err != nil {
		t.Fatalf("writer commit failed: %T", err)
	}
	if got, err := first.Next(ctx); err != nil || got != 12 {
		t.Fatalf("first committed notification revision = %d, %v; want 12", got, err)
	}
	for i, item := range ids[2:] {
		before := int64(12 + i)
		if err := stageRevisionLiveRead(t, ctx, writerPool, actor.UserID, before, item).Commit(ctx); err != nil {
			t.Fatalf("coalescing writer commit failed: %T", err)
		}
		want[actor.UserID] = before + 1
		reader.requirePolled(t, ctx, want)
	}
	if got, err := second.Next(ctx); err != nil || got != 14 {
		t.Fatalf("slow subscriber revision = %d, %v; want latest committed 14", got, err)
	}
	if got, err := first.Next(ctx); err != nil || got != 14 {
		t.Fatalf("owner revision = %d, %v; want 14", got, err)
	}
	// The other owner must have no queued version despite those commits.
	quietRevisionLive(t, ctx, other, limits.Interval)
	requireRevisionLiveSnapshot(t, ctx, reader.RevisionReader, actor, entity.Snapshot{Version: 14})
	second.Close()
	want = map[uuid.UUID]int64{actor.UserID: 14, foreign.UserID: 100}
	replacement, err := hub.Subscribe(ctx, actor, 14)
	if err != nil {
		t.Fatalf("released owner slot was not reusable: %v", err)
	}
	replacement.Close()
	first.Close()
	delete(want, actor.UserID)
	reader.requirePolled(t, ctx, want)
}

func quietRevisionLive(t *testing.T, parent context.Context, sub outbound.StreamSubscription, window time.Duration) {
	t.Helper()
	ctx, cancel := context.WithTimeout(parent, window)
	defer cancel()
	if got, err := sub.Next(ctx); !errors.Is(err, context.DeadlineExceeded) || parent.Err() != nil {
		t.Fatalf("expected no pending revision, got %d, %v", got, err)
	}
}

func TestRevisionLiveVisibilityAndAuthorization(t *testing.T) {
	ctx, pool := revisionLivePool(t)
	old := testkit.Actor()
	old.UserID, old.Role = uuid.New(), auth.Moderator
	current := old
	current.Role, current.SessionIAT = auth.User, 150
	foreign := current
	foreign.UserID = uuid.New()
	missing := current
	missing.UserID = uuid.New()
	seedRevisionLiveOwner(t, ctx, pool, current.UserID, math.MaxInt64, 1, true)
	seedRevisionLiveOwner(t, ctx, pool, foreign.UserID, 42, 2, false)

	reader := NewRevisionReader(pool)
	requireRevisionLiveSnapshot(t, ctx, reader, missing, entity.Snapshot{})
	versions, err := reader.Versions(ctx, []uuid.UUID{current.UserID, missing.UserID})
	if err != nil || !maps.Equal(versions, map[uuid.UUID]int64{current.UserID: math.MaxInt64}) {
		t.Fatalf("owner-scoped batch = %v, %v", versions, err)
	}
	var wrote bool
	err = pool.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM recipient_state WHERE recipient_id=$1) OR EXISTS (SELECT 1 FROM inbox_items WHERE recipient_id=$1) OR EXISTS (SELECT 1 FROM effect_receipts WHERE recipient_id=$1)", missing.UserID).Scan(&wrote)
	if err != nil || wrote {
		t.Fatalf("missing recipient produced state or effects: %T", err)
	}

	clock := testkit.NewClock(time.Unix(200, 0))
	revocations := new(testkit.Revocations)
	svc := realtime.NewSnapshotService(reader, clock, revocations)
	for _, tc := range []struct {
		actor   auth.Actor
		version realtime.Version
		unread  int64
	}{{old, math.MaxInt64, 2}, {current, math.MaxInt64, 1}, {foreign, 42, 2}} {
		snapshot, err := svc.Read(ctx, tc.actor)
		if err != nil || snapshot != (realtime.Snapshot{Version: tc.version, UnreadCount: tc.unread}) {
			t.Fatalf("isolated %s snapshot = %+v, %v", tc.actor.Role, snapshot, err)
		}
	}
	// The old token still has its original role until the original-iat cutoff.
	revocations.Set(125, false)
	if _, err := svc.Read(ctx, old); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("old original session was not revoked: %v", err)
	}
	snapshot, err := svc.Read(ctx, current)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(snapshot)
	if err != nil || string(encoded) != "{\"version\":\"9223372036854775807\",\"unread_count\":1}" {
		t.Fatalf("exact current-token wire snapshot = %s, %v", encoded, err)
	}
	revocations.Set(125, true)
	if _, err := svc.Read(ctx, current); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("revocation outage = %v, want unavailable", err)
	}
}

func TestRevisionLiveCanceledSnapshotReleasesConnection(t *testing.T) {
	ctx, pool := revisionLivePool(t)
	actor := testkit.Actor()
	actor.UserID = uuid.New()
	seedRevisionLiveOwner(t, ctx, pool, actor.UserID, 3, 1, false)
	readContext, cancel := context.WithCancel(ctx)
	defer cancel()
	var readPinned bool
	reader := newRevisionReader(revisionLiveBegin{Pool: pool, beforeRead: func(ctx context.Context, tx pgx.Tx) error {
		var version int64
		if err := tx.QueryRow(ctx, "SELECT version FROM recipient_state WHERE recipient_id=$1", actor.UserID).Scan(&version); err != nil {
			return err
		}
		readPinned = version == 3
		cancel()
		return nil // Let the production read and deferred rollback handle cancellation.
	}})
	if _, err := reader.Snapshot(readContext, actor); !errors.Is(err, context.Canceled) || !readPinned {
		t.Fatalf("canceled live snapshot = %v, pinned = %t", err, readPinned)
	}
	if len(reader.slots) != 0 || pool.Stat().AcquiredConns() != 0 {
		t.Fatal("canceled PostgreSQL snapshot retained a read slot or connection")
	}
	requireRevisionLiveSnapshot(t, ctx, NewRevisionReader(pool), actor, entity.Snapshot{Version: 3, UnreadCount: 1})
}
