package realtime

import (
	"context"
	"encoding/hex"
	"errors"
	"maps"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"go-judge-system/services/notification/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/notification/internal/adapter/outbound/stream"
	usecase "go-judge-system/services/notification/internal/application/usecase/realtime"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

type c04ReplicaResource struct {
	Pool     *pgxpool.Pool
	Listener net.Listener
}

// Central seeds six ordinary unread items and one unread moderator digest for
// Owner, and one ordinary unread item for Other in the disposable owning DB.
type c04FixtureSeed struct {
	Owner, Other uuid.UUID
	OwnerItems   [6]uuid.UUID
	OtherItem    uuid.UUID
}

type c04FixtureResources struct {
	AuthorizationRef string
	SourceSHA        string
	Nodes            [2]c04ReplicaResource
	Seed             c04FixtureSeed
}

// runC04OwningReplicaFixture is the central enrollment entry point. It does
// not acquire a database, allocate a listener, or read credentials from env.
// Central supplies a bounded context and retains ownership of rejected inputs.
// Accepted pools and listeners are dedicated to this fixture and closed on exit.
func runC04OwningReplicaFixture(t *testing.T, ctx context.Context, resources c04FixtureResources) {
	t.Helper()
	endpoints, err := resources.validate(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, node := range resources.Nodes {
		t.Cleanup(func() {
			if err := node.Listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Errorf("C04 enrolled listener close failed: %T", err)
			}
			node.Pool.Close()
			if node.Pool.Stat().TotalConns() != 0 {
				t.Error("C04 pool still has connections after close")
			}
		})
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	for _, node := range resources.Nodes {
		verifyC04OwningNode(t, ctx, node, resources.SourceSHA)
	}

	seed := resources.Seed
	now := time.Now()
	user := auth.Actor{UserID: seed.Owner, Role: auth.User, SessionIAT: now.Add(-time.Minute).Unix(), SessionEXP: now.Add(5 * time.Minute).Unix(), TrustedIngress: true}
	moderator := user
	moderator.Role = auth.Moderator
	oldModerator := moderator
	oldModerator.SessionIAT++
	other := user
	other.UserID = seed.Other
	probe := &c04ScopeProbe{done: make(chan struct{})}
	paused := &c04SnapshotPause{
		actor: oldModerator, fixture: ctx, entered: make(chan struct{}),
		canceled: make(chan struct{}), release: make(chan struct{}),
	}
	a, aReader := newC04OwningReplica(t, ctx, resources.Nodes[0], endpoints[0], paused, probe)
	b, bReader := newC04OwningReplica(t, ctx, resources.Nodes[1], endpoints[1], nil, nil)
	writer := resources.Nodes[0].Pool
	effects := c04EffectCount(t, ctx, writer, seed)
	current := c04SeedVersion(t, ctx, aReader, user, 6)
	foreign := c04SeedVersion(t, ctx, bReader, other, 1)

	// Keep the second owner active so polling can show that a canceled owner
	// has left the hub rather than simply observing silence on an idle hub.
	live := b.connect(t, ctx, user, "", replicaSnapshotFrame(current, 6))
	sentinelA := a.connect(t, ctx, other, "", replicaSnapshotFrame(foreign, 1))
	sentinelB := b.connect(t, ctx, other, "", replicaSnapshotFrame(foreign, 1))
	unmodified := map[uuid.UUID]int64{user.UserID: current, other.UserID: foreign}
	c04FixtureMarkRead(t, ctx, writer, user.UserID, current+1, seed.OwnerItems[:1], false, func() {
		bReader.awaitPolls(t, ctx, unmodified)
	})
	bReader.awaitPolls(t, ctx, unmodified)

	// The rollback must produce no frame. The next observable record must be
	// the committed watermark, two increments ahead, from polling the other pool.
	c04FixtureMarkRead(t, ctx, writer, user.UserID, current+2, seed.OwnerItems[:2], true, nil)
	current += 2
	live.expect(t, replicaChangedFrame(current))
	live.cancel()
	_ = live.body.Close()
	onlyOther := map[uuid.UUID]int64{other.UserID: foreign}
	bReader.awaitPolls(t, ctx, onlyOther)

	// Only the other owner is subscribed when this commit occurs.
	c04FixtureMarkRead(t, ctx, writer, user.UserID, current+1, seed.OwnerItems[2:3], true, nil)
	current++
	for i, lastID := range []string{usecase.Version(current - 1).String(), "9223372036854775807", ""} {
		count := int64(3 - i)
		streamUser := b.connect(t, ctx, user, lastID, replicaSnapshotFrame(current, count))
		streamMod := a.connect(t, ctx, moderator, lastID, replicaSnapshotFrame(current, count+1))
		bReader.awaitPolls(t, ctx, map[uuid.UUID]int64{user.UserID: current, other.UserID: foreign})
		c04FixtureMarkRead(t, ctx, writer, user.UserID, current+1, seed.OwnerItems[i+3:i+4], true, nil)
		current++
		streamUser.expect(t, replicaChangedFrame(current))
		streamMod.expect(t, replicaChangedFrame(current))
		// Exercise transport disconnect separately from explicit request cancel.
		_ = streamUser.body.Close()
		streamMod.cancel()
		_ = streamMod.body.Close()
		aReader.awaitPolls(t, ctx, onlyOther)
		bReader.awaitPolls(t, ctx, onlyOther)
	}

	c04AssertCanceledScope(t, ctx, a, b, oldModerator, user, current, paused, probe)
	// A committed write for the other recipient is the next frame on its stream.
	c04FixtureMarkRead(t, ctx, writer, other.UserID, foreign+1, []uuid.UUID{seed.OtherItem}, true, nil)
	for _, sentinel := range []c04WireStream{sentinelA, sentinelB} {
		sentinel.expect(t, replicaChangedFrame(foreign+1))
		_ = sentinel.body.Close()
	}
	for _, row := range []struct {
		owner uuid.UUID
		count int64
	}{{user.UserID, 7}, {other.UserID, 1}} {
		var count int64
		err := writer.QueryRow(ctx, "SELECT count(*) FROM inbox_items WHERE recipient_id = $1", row.owner).Scan(&count)
		if err != nil || count != row.count {
			t.Fatalf("C04 unexpected inbox effects: got count %d, want %d (SQL error %T)", count, row.count, err)
		}
	}
	if c04EffectCount(t, ctx, writer, seed) != effects {
		t.Fatal("C04 streaming changed the seeded recipients effect receipt count")
	}
}

func c04EffectCount(t *testing.T, ctx context.Context, pool *pgxpool.Pool, seed c04FixtureSeed) int64 {
	t.Helper()
	var count int64
	err := pool.QueryRow(ctx, "SELECT count(*) FROM effect_receipts WHERE recipient_id IN ($1, $2)", seed.Owner, seed.Other).Scan(&count)
	if err != nil {
		t.Fatalf("C04 effect receipt count query failed: %T", err)
	}
	return count
}

func (r c04FixtureResources) validate(ctx context.Context) ([2]string, error) {
	endpoints, err := validateC04Enrollment(ctx, r.AuthorizationRef, r.SourceSHA, r.Nodes)
	if err != nil {
		return endpoints, err
	}
	ids := []uuid.UUID{r.Seed.Owner, r.Seed.Other, r.Seed.OtherItem}
	ids = append(ids, r.Seed.OwnerItems[:]...)
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			return endpoints, errors.New("C04 requires distinct, non-zero IDs for the enrolled seed data")
		}
		seen[id] = true
	}
	return endpoints, nil
}

func verifyC04OwningNode(t *testing.T, ctx context.Context, node c04ReplicaResource, sourceSHA string) {
	t.Helper()
	if err := postgres.VerifySchema(ctx, node.Pool); err != nil {
		t.Fatal("C04 enrolled schema or runtime privileges did not match Notification")
	}
	var marker string
	err := node.Pool.QueryRow(ctx, "SELECT shobj_description(oid, 'pg_database') FROM pg_database WHERE datname = current_database()").Scan(&marker)
	if err != nil || marker != "AstraCode disposable Notification fixture:"+sourceSHA {
		t.Fatal("C04 owning database marker did not match the enrolled source")
	}
}

func validateC04Enrollment(ctx context.Context, authorizationRef, sourceSHA string, nodes [2]c04ReplicaResource) ([2]string, error) {
	var endpoints [2]string
	if _, bounded := ctx.Deadline(); !bounded || ctx.Err() != nil {
		return endpoints, errors.New("C04 requires a live context with a central resource deadline")
	}
	if _, err := hex.DecodeString(sourceSHA); err != nil || len(sourceSHA) != 40 || strings.TrimSpace(authorizationRef) == "" {
		return endpoints, errors.New("C04 requires the enrolled source SHA and authorization reference")
	}
	if nodes[0].Pool == nodes[1].Pool {
		return endpoints, errors.New("C04 requires distinct enrolled pools")
	}
	var host net.IP
	var port uint16
	for i, node := range nodes {
		if node.Pool == nil || node.Listener == nil {
			return endpoints, errors.New("C04 requires two pools and two listeners supplied by central")
		}
		endpoint, err := c04ListenerURL(node.Listener.Addr())
		if err != nil {
			return endpoints, err
		}
		endpoints[i] = endpoint
		config := node.Pool.Config().ConnConfig
		ip := net.ParseIP(config.Host)
		if !ip.IsLoopback() || config.Port == 0 || config.Database != "notification_db" || config.User != "notification_app" {
			return endpoints, errors.New("C04 pools must target the loopback owning database and role")
		}
		for _, fallback := range config.Fallbacks {
			if !net.ParseIP(fallback.Host).Equal(ip) || fallback.Port != config.Port {
				return endpoints, errors.New("C04 pool fallback must target the enrolled loopback address")
			}
		}
		if i > 0 && (!ip.Equal(host) || config.Port != port || endpoints[0] == endpoints[1]) {
			return endpoints, errors.New("C04 requires the same database endpoint and independent listeners")
		}
		host, port = ip, config.Port
	}
	return endpoints, nil
}

type c04Clock struct{}

func (c04Clock) Now() time.Time { return time.Now() }

type c04SnapshotPause struct {
	actor                      auth.Actor
	fixture                    context.Context
	entered, canceled, release chan struct{}
}

type c04OwningReader struct {
	*postgres.RevisionReader
	pause    *c04SnapshotPause
	polls    chan replicaPoll
	sequence atomic.Uint64
}

func (r *c04OwningReader) Snapshot(ctx context.Context, actor auth.Actor) (entity.Snapshot, error) {
	snapshot, err := r.RevisionReader.Snapshot(ctx, actor)
	if err != nil || r.pause == nil || actor != r.pause.actor {
		return snapshot, err
	}
	close(r.pause.entered)
	select {
	case <-ctx.Done():
		close(r.pause.canceled)
	case <-r.pause.fixture.Done():
		return entity.Snapshot{}, r.pause.fixture.Err()
	}
	select {
	case <-r.pause.release:
		return snapshot, nil // A delayed result from the old scope.
	case <-r.pause.fixture.Done():
		return entity.Snapshot{}, r.pause.fixture.Err()
	}
}

func (r *c04OwningReader) Versions(ctx context.Context, owners []uuid.UUID) (map[uuid.UUID]int64, error) {
	seq := r.sequence.Add(1)
	versions, err := r.RevisionReader.Versions(ctx, owners)
	if err == nil {
		select {
		case r.polls <- replicaPoll{seq, versions}:
		default:
		}
	}
	return versions, err
}

func (r *c04OwningReader) awaitPolls(t *testing.T, ctx context.Context, want map[uuid.UUID]int64) {
	t.Helper()
	barrier := r.sequence.Load()
	var prev replicaPoll
	for {
		select {
		case poll := <-r.polls:
			if poll.sequence <= barrier {
				continue
			}
			// The hub finishes publishing one read before starting the next
			// cycle. Two matches exclude a sample started before this assertion.
			if prev.sequence != 0 && poll.sequence == prev.sequence+1 && maps.Equal(prev.versions, want) && maps.Equal(poll.versions, want) {
				return
			}
			prev = poll
		case <-ctx.Done():
			t.Fatal("C04 polls did not observe the expected committed owners and versions")
		}
	}
}

func newC04OwningReplica(t *testing.T, ctx context.Context, node c04ReplicaResource, endpoint string,
	pause *c04SnapshotPause, probe *c04ScopeProbe,
) (c04HTTP, *c04OwningReader) {
	t.Helper()
	reader := &c04OwningReader{RevisionReader: postgres.NewRevisionReader(node.Pool), pause: pause, polls: make(chan replicaPoll, 32)}
	clock := c04Clock{}
	revocations := new(testkit.Revocations)
	keys, err := auth.NewTickets([]byte(ticketKey), ticketIssuer, ticketKID)
	if err != nil {
		t.Fatalf("C04 ticket policy setup failed: %T", err)
	}
	tickets := usecase.NewTicketService(keys, clock, revocations)
	limits := stream.DefaultLimits()
	limits.Connections, limits.PerOwner = 2, 1
	hub, err := stream.NewHub(reader, clock, revocations, limits)
	if err != nil {
		t.Fatalf("C04 hub setup failed: %T", err)
	}
	snapshots := usecase.NewSnapshotService(reader, clock, revocations)
	handler := NewStreamHandler(tickets, snapshots, hub, clock, revocations, testOrigin)
	return startC04HTTP(t, ctx, node.Listener, endpoint, handler, hub, tickets, probe), reader
}

func c04SeedVersion(t *testing.T, ctx context.Context, reader *c04OwningReader, actor auth.Actor, count int64) int64 {
	t.Helper()
	snapshot, err := reader.Snapshot(ctx, actor)
	if err != nil || snapshot.UnreadCount != count || snapshot.Version < 0 || snapshot.Version > (1<<63)-7 {
		t.Fatalf("C04 seed snapshot does not match fixture: version %d, unread %d, SQL error %T", snapshot.Version, snapshot.UnreadCount, err)
	}
	return snapshot.Version
}

func c04FixtureMarkRead(t *testing.T, ctx context.Context, pool *pgxpool.Pool, owner uuid.UUID, want int64, items []uuid.UUID,
	commit bool, whileOpen func(),
) {
	t.Helper()
	_, _, err := writeC04FixtureTransition(ctx, pool, owner, want, items, commit, whileOpen)
	if err != nil {
		t.Fatalf("C04 fixture transition failed: %v", err)
	}
}

func writeC04FixtureTransition(ctx context.Context, pool *pgxpool.Pool, owner uuid.UUID, want int64, items []uuid.UUID,
	commit bool, whileOpen func(),
) (started, ack time.Time, err error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return started, ack, errors.New("could not start fixture transaction")
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var version int64
	err = tx.QueryRow(ctx, "SELECT version FROM recipient_state WHERE recipient_id = $1 FOR UPDATE", owner).Scan(&version)
	if err != nil || version != want-int64(len(items)) {
		return started, ack, errors.New("fixture write could not lock the expected owner version")
	}
	for _, item := range items {
		tag, err := tx.Exec(ctx, "UPDATE inbox_items SET read_at = clock_timestamp() WHERE recipient_id = $1 AND id = $2 AND read_at IS NULL AND kind <> 'moderator_digest'", owner, item)
		if err != nil || tag.RowsAffected() != 1 {
			return started, ack, errors.New("fixture write could not find the enrolled unread item")
		}
	}
	// The inbox transition and its recipient watermark are atomic.
	err = tx.QueryRow(ctx, "UPDATE recipient_state SET version = version + $2 WHERE recipient_id = $1 RETURNING version", owner, int64(len(items))).Scan(&version)
	if err != nil || version != want {
		return started, ack, errors.New("could not stage the expected recipient version")
	}
	if whileOpen != nil {
		whileOpen()
	}
	if !commit {
		if err := tx.Rollback(ctx); err != nil {
			return started, ack, errors.New("could not roll back fixture transaction")
		}
		return started, ack, nil
	}
	started = time.Now()
	if err := tx.Commit(ctx); err != nil {
		return started, ack, errors.New("fixture commit could not be confirmed")
	}
	return started, time.Now(), nil
}

func c04AssertCanceledScope(t *testing.T, ctx context.Context, a, b c04HTTP, oldActor, newActor auth.Actor, version int64,
	paused *c04SnapshotPause, probe *c04ScopeProbe,
) {
	t.Helper()
	oldContext, cancel := context.WithCancel(ctx)
	defer cancel()
	request := a.request(t, oldContext, oldActor, "")
	request.Header.Set(c04ScopeProbeHeader, "canceled")
	clientDone := make(chan error, 1)
	go func() {
		response, err := a.client.Do(request)
		if response != nil {
			_ = response.Body.Close()
		}
		clientDone <- err
	}()
	receive(t, paused.entered)
	cancel()
	receive(t, paused.canceled)
	current := b.connect(t, ctx, newActor, usecase.Version(version).String(), replicaSnapshotFrame(version, 0))
	close(paused.release)
	receive(t, probe.done)
	clientErr := receive(t, clientDone)
	if probe.wrote.Load() || !errors.Is(clientErr, context.Canceled) {
		t.Fatal("C04 canceled scope attempted a response or failed to disconnect")
	}
	current.cancel()
	_ = current.body.Close()
}
