package realtime

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"go-judge-system/services/notification/internal/adapter/outbound/stream"
	usecase "go-judge-system/services/notification/internal/application/usecase/realtime"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

// replicaStore models only committed rows. It has no reference to a hub and
// does not notify readers. One commit publishes all of its effects atomically.
type replicaStore struct {
	mu      sync.Mutex
	rows    map[uuid.UUID][]entity.Kind
	effects int
}

func (s *replicaStore) snapshot(_ context.Context, actor auth.Actor) (entity.Snapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rows := s.rows[actor.UserID]
	snapshot := entity.Snapshot{Version: int64(len(rows))}
	for _, kind := range rows {
		if actor.Visible(actor.UserID, string(kind)) {
			snapshot.UnreadCount++
		}
	}
	return snapshot, nil
}

func (s *replicaStore) versions(owners []uuid.UUID) map[uuid.UUID]int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	result := make(map[uuid.UUID]int64, len(owners))
	for _, owner := range owners {
		result[owner] = int64(len(s.rows[owner]))
	}
	return result
}

func (s *replicaStore) requireEffects(t *testing.T, want int) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.effects != want {
		t.Fatalf("durable effects = %d, want %d", s.effects, want)
	}
}

type replicaWrite struct {
	store   *replicaStore
	owner   uuid.UUID
	pending []entity.Kind
}

func (w *replicaWrite) commit() {
	w.store.mu.Lock()
	defer w.store.mu.Unlock()
	w.store.rows[w.owner] = append(w.store.rows[w.owner], w.pending...)
	w.store.effects += len(w.pending)
	w.pending = nil
}

func (w *replicaWrite) rollback() {
	w.pending = nil
}

type replicaPoll struct {
	sequence uint64
	versions map[uuid.UUID]int64
}

type localReplica struct {
	store   *replicaStore
	handler streamHandler
	polls   chan replicaPoll
	read    atomic.Uint64
}

func newLocalReplica(t *testing.T, store *replicaStore) *localReplica {
	t.Helper()
	replica := &localReplica{store: store, polls: make(chan replicaPoll, 32)}
	tickets, err := auth.NewTickets([]byte(ticketKey), ticketIssuer, ticketKID)
	if err != nil {
		t.Fatal(err)
	}
	clock := testkit.NewClock(time.Unix(200, 0))
	revocations := new(testkit.Revocations)
	reader := versionsFunc(func(_ context.Context, owners []uuid.UUID) (map[uuid.UUID]int64, error) {
		sequence := replica.read.Add(1)
		versions := store.versions(owners)
		select {
		case replica.polls <- replicaPoll{sequence, versions}:
		default:
		}
		return versions, nil
	})
	limits := stream.DefaultLimits()
	limits.Interval, limits.Connections, limits.PerOwner = 75*time.Millisecond, 2, 1
	hub, err := stream.NewHub(reader, clock, revocations, limits)
	if err != nil {
		t.Fatal(err)
	}
	snapshots := usecase.NewSnapshotService(revisionFunc(store.snapshot), clock, revocations)
	replica.handler = NewStreamHandler(usecase.NewTicketService(tickets, clock, revocations),
		snapshots, hub, clock, revocations, testOrigin).(streamHandler)
	// Keep protocol timers dormant. The hub uses its real polling loop; tests
	// synchronize on completed read cycles and flushed frames, never sleeps.
	replica.handler.withTimeout = func(ctx context.Context, _ time.Duration) (context.Context, context.CancelFunc) {
		return context.WithCancel(ctx)
	}

	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = hub.Run(ctx)
	}()
	t.Cleanup(func() {
		stop()
		receive(t, done)
	})
	return replica
}

func (r *localReplica) stage(owner uuid.UUID, kinds ...entity.Kind) *replicaWrite {
	return &replicaWrite{r.store, owner, kinds}
}

func (r *localReplica) awaitPolls(t *testing.T, want map[uuid.UUID]int64) {
	t.Helper()
	start := r.read.Load()
	deadline := time.NewTimer(4 * time.Second)
	defer deadline.Stop()
	var previous replicaPoll
	for {
		select {
		case poll := <-r.polls:
			if poll.sequence <= start {
				continue
			}
			// One batch handles both owners. Consecutive observations mean
			// the hub has already applied the preceding read's result.
			if poll.sequence == previous.sequence+1 && maps.Equal(previous.versions, want) && maps.Equal(poll.versions, want) {
				return
			}
			previous = poll
		case <-deadline.C:
			t.Fatalf("wanted two consecutive polls of %v; last observation was %v", want, previous.versions)
		}
	}
}

type replicaConnection struct {
	response   *streamRecorder
	done       <-chan struct{}
	disconnect context.CancelFunc
}

func (r *localReplica) start(t *testing.T, actor auth.Actor, lastID string) replicaConnection {
	t.Helper()
	ticket, err := r.handler.tickets.Issue(t.Context(), actor)
	if err != nil {
		t.Fatalf("could not issue fixture ticket: %v", err)
	}
	request := httptest.NewRequest(http.MethodGet, pathStream+"?ticket="+url.QueryEscape(ticket.Value), nil)
	if lastID != "" {
		request.Header.Set("Last-Event-ID", lastID)
	}
	response := newStreamRecorder()
	done, disconnect := serveStream(t, r.handler, response, request)
	return replicaConnection{response, done, disconnect}
}

func (r *localReplica) connect(t *testing.T, actor auth.Actor, lastID string, version, count int64) replicaConnection {
	t.Helper()
	c := r.start(t, actor, lastID)
	requireFrame(t, c.response, retryFrame)
	requireFrame(t, c.response, replicaSnapshotFrame(version, count))
	return c
}

func (c replicaConnection) closeAndCheck(t *testing.T, frames string) {
	t.Helper()
	c.disconnect()
	receive(t, c.done)
	if body := c.response.Body.String(); body != frames {
		t.Fatalf("unexpected stream body: %q, want %q", body, frames)
	}
}

func replicaSnapshotFrame(version, count int64) string {
	return fmt.Sprintf("event: notification.snapshot\nid: %d\ndata: {\"version\":\"%d\",\"unread_count\":%d}\n\n", version, version, count)
}

func replicaChangedFrame(version int64) string {
	return fmt.Sprintf("event: notification.changed\nid: %d\ndata: {\"version\":\"%d\"}\n\n", version, version)
}

func TestReplicaFixtureCommitRollbackAndCleanup(t *testing.T) {
	store := &replicaStore{rows: make(map[uuid.UUID][]entity.Kind)}
	left, right := newLocalReplica(t, store), newLocalReplica(t, store)
	owner, other := testkit.Actor(), testkit.Actor()
	other.UserID = uuid.MustParse("22222222-2222-4222-8222-222222222222")

	right.stage(owner.UserID, entity.ContestStartingSoon).commit()
	right.stage(other.UserID, entity.ContestStartingSoon).commit()
	connected := left.connect(t, owner, "", 1, 1)
	sentinel := left.connect(t, other, "", 1, 1)
	remote := right.connect(t, other, "", 1, 1)

	uncommitted := right.stage(owner.UserID, entity.ContestStartingSoon)
	left.awaitPolls(t, map[uuid.UUID]int64{owner.UserID: 1, other.UserID: 1})
	duringWrite := right.connect(t, owner, "", 1, 1)
	uncommitted.rollback()
	right.awaitPolls(t, map[uuid.UUID]int64{owner.UserID: 1, other.UserID: 1})
	duringWrite.closeAndCheck(t, retryFrame+replicaSnapshotFrame(1, 1))
	left.awaitPolls(t, map[uuid.UUID]int64{owner.UserID: 1, other.UserID: 1})
	store.requireEffects(t, 2)

	// A two-effect commit jumps over the rolled-back version. A later flush
	// and the exact body make the assertion independent of handler scheduling.
	right.stage(owner.UserID, entity.ContestStartingSoon, entity.ContestStartingSoon).commit()
	requireFrame(t, connected.response, replicaChangedFrame(3))
	connected.closeAndCheck(t, retryFrame+replicaSnapshotFrame(1, 1)+replicaChangedFrame(3))
	left.awaitPolls(t, map[uuid.UUID]int64{other.UserID: 1})
	right.awaitPolls(t, map[uuid.UUID]int64{other.UserID: 1})

	// With the other owner still connected, admission of a replacement proves
	// both the released global slot and reusability of the original owner slot.
	replacement := left.connect(t, owner, "", 3, 3)
	replacement.closeAndCheck(t, retryFrame+replicaSnapshotFrame(3, 3))

	right.stage(other.UserID, entity.ContestStartingSoon).commit()
	requireFrame(t, sentinel.response, replicaChangedFrame(2))
	requireFrame(t, remote.response, replicaChangedFrame(2))
	sentinel.closeAndCheck(t, retryFrame+replicaSnapshotFrame(1, 1)+replicaChangedFrame(2))
	remote.closeAndCheck(t, retryFrame+replicaSnapshotFrame(1, 1)+replicaChangedFrame(2))
	store.requireEffects(t, 5)
}

func TestReplicaFixtureReconnectUsesCurrentScope(t *testing.T) {
	for _, tc := range []struct{ name, lastID string }{
		{"old", "1"},
		{"future", "9223372036854775807"},
		{"missing", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &replicaStore{rows: make(map[uuid.UUID][]entity.Kind)}
			left, right := newLocalReplica(t, store), newLocalReplica(t, store)
			user := testkit.Actor()
			moderator := user
			moderator.Role = auth.Moderator
			user.SessionIAT = 150
			right.stage(user.UserID, entity.ContestStartingSoon, entity.ModeratorDigest).commit()
			original := left.connect(t, moderator, "", 2, 2)
			original.closeAndCheck(t, retryFrame+replicaSnapshotFrame(2, 2))

			// No replica is subscribed to this owner when versions 3-4 commit.
			// Reconnecting to the other replica must read its current snapshot.
			right.stage(user.UserID, entity.ContestStartingSoon, entity.ModeratorDigest).commit()
			reconnected := right.connect(t, user, tc.lastID, 4, 2)
			privileged := left.connect(t, moderator, tc.lastID, 4, 4)
			store.requireEffects(t, 4)
			left.awaitPolls(t, map[uuid.UUID]int64{user.UserID: 4})
			right.awaitPolls(t, map[uuid.UUID]int64{user.UserID: 4})

			// A follow-up commit is metadata-only for both accepted token roles.
			left.stage(user.UserID, entity.ModeratorDigest).commit()
			requireFrame(t, reconnected.response, replicaChangedFrame(5))
			requireFrame(t, privileged.response, replicaChangedFrame(5))
			reconnected.closeAndCheck(t, retryFrame+replicaSnapshotFrame(4, 2)+replicaChangedFrame(5))
			privileged.closeAndCheck(t, retryFrame+replicaSnapshotFrame(4, 4)+replicaChangedFrame(5))
			store.requireEffects(t, 5)
		})
	}
}

func TestReplicaFixtureCanceledScopeDropsDelayedSnapshot(t *testing.T) {
	store := &replicaStore{rows: make(map[uuid.UUID][]entity.Kind)}
	left, right := newLocalReplica(t, store), newLocalReplica(t, store)
	user := testkit.Actor()
	moderator := user
	moderator.Role = auth.Moderator
	user.SessionIAT = 150
	right.stage(user.UserID, entity.ContestStartingSoon, entity.ModeratorDigest).commit()

	reading, release := make(chan struct{}), make(chan struct{})
	paused := revisionFunc(func(ctx context.Context, actor auth.Actor) (entity.Snapshot, error) {
		snapshot, err := store.snapshot(ctx, actor)
		close(reading)
		// Model a completed older-scope read whose result arrives late.
		select {
		case <-release:
			return snapshot, err
		case <-t.Context().Done():
			return entity.Snapshot{}, t.Context().Err()
		}
	})
	left.handler.snapshots = usecase.NewSnapshotService(paused, left.handler.clock, left.handler.revocations)
	old := left.start(t, moderator, "")
	receive(t, reading)
	old.disconnect()

	right.stage(user.UserID, entity.ContestStartingSoon).commit()
	current := right.connect(t, user, "2", 3, 2)
	close(release)
	old.closeAndCheck(t, "")
	current.closeAndCheck(t, retryFrame+replicaSnapshotFrame(3, 2))
	store.requireEffects(t, 3)
}
