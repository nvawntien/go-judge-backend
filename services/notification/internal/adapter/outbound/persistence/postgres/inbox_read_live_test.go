package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
)

func TestReadRetryAfterMutation(t *testing.T) {
	ctx, pool := invariantPool(t, false)

	t.Run("first_and_repeated_read_retains_first_timestamp_and_single_version_bump", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		userID := uuid.New()
		seedRecipientState(ctx, t, pool, userID, 1)
		item1 := uuid.New()
		item2 := uuid.New()
		t0 := time.Date(2026, 12, 8, 8, 0, 0, 0, time.UTC)
		seedModerationItem(ctx, t, pool, userID, item1, t0, "1001", nil)
		seedModerationItem(ctx, t, pool, userID, item2, t0.Add(time.Second), "1002", nil)

		actor := auth.Actor{UserID: userID, Role: auth.User, SessionIAT: 100, SessionEXP: 1000, TrustedIngress: true}
		store := NewInboxStore(pool)

		first, err := store.MarkReadOwned(ctx, actor, item1)
		if err != nil {
			t.Fatalf("first MarkReadOwned err: %v", err)
		}
		if first.ID != item1 || first.ReadAt.IsZero() || first.Version != 2 || first.UnreadCount != 1 {
			t.Fatalf("unexpected first ReadState: %+v", first)
		}

		retry, err := store.MarkReadOwned(ctx, actor, item1)
		if err != nil {
			t.Fatalf("retry MarkReadOwned err: %v", err)
		}
		if retry.ID != item1 || !retry.ReadAt.Equal(first.ReadAt) || retry.Version != 2 || retry.UnreadCount != 1 {
			t.Fatalf("unexpected retry ReadState (must preserve read_at and not bump version): %+v", retry)
		}

		var dbVersion int64
		var dbReadAt pgtype.Timestamptz
		if err := pool.QueryRow(ctx, `SELECT version FROM recipient_state WHERE recipient_id=$1`, userID.String()).Scan(&dbVersion); err != nil {
			t.Fatalf("query recipient_state: %v", err)
		}
		if err := pool.QueryRow(ctx, `SELECT read_at FROM inbox_items WHERE id=$1`, item1.String()).Scan(&dbReadAt); err != nil {
			t.Fatalf("query inbox_items: %v", err)
		}
		if dbVersion != 2 || !dbReadAt.Valid || !dbReadAt.Time.UTC().Equal(first.ReadAt) {
			t.Fatalf("unexpected DB state: version=%d read_at=%v", dbVersion, dbReadAt)
		}
	})

	t.Run("retry_after_intervening_insert_returns_newer_version_and_count_without_extra_bump", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		userID := uuid.New()
		seedRecipientState(ctx, t, pool, userID, 1)
		item1 := uuid.New()
		t0 := time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC)
		seedModerationItem(ctx, t, pool, userID, item1, t0, "2001", nil)

		actor := auth.Actor{UserID: userID, Role: auth.User, SessionIAT: 100, SessionEXP: 1000, TrustedIngress: true}
		store := NewInboxStore(pool)

		first, err := store.MarkReadOwned(ctx, actor, item1)
		if err != nil {
			t.Fatalf("first MarkReadOwned err: %v", err)
		}
		if first.Version != 2 || first.UnreadCount != 0 {
			t.Fatalf("unexpected first state: %+v", first)
		}

		// Intervening insert with recipient_state lock and version bump (like ApplyFactOnce).
		item2 := uuid.New()
		tx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer rollback(tx)
		if _, err := tx.Exec(ctx, `SELECT version FROM recipient_state WHERE recipient_id=$1 FOR UPDATE`, userID.String()); err != nil {
			t.Fatal(err)
		}
		seedModerationItemTx(ctx, t, tx, userID, item2, t0.Add(time.Minute), "2002", nil)
		if _, err := tx.Exec(ctx, `UPDATE recipient_state SET version=version+1 WHERE recipient_id=$1`, userID.String()); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}

		retry, err := store.MarkReadOwned(ctx, actor, item1)
		if err != nil {
			t.Fatalf("retry after insert err: %v", err)
		}
		if !retry.ReadAt.Equal(first.ReadAt) {
			t.Fatalf("first read_at mutated: got %v, want %v", retry.ReadAt, first.ReadAt)
		}
		if retry.Version != 3 || retry.UnreadCount != 1 {
			t.Fatalf("retry did not return latest coherent version/count: %+v", retry)
		}
	})

	t.Run("retry_after_other_item_read_returns_newer_version_and_lower_count_without_extra_bump", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		userID := uuid.New()
		seedRecipientState(ctx, t, pool, userID, 1)
		item1 := uuid.New()
		item2 := uuid.New()
		t0 := time.Date(2026, 12, 8, 9, 30, 0, 0, time.UTC)
		seedModerationItem(ctx, t, pool, userID, item1, t0, "2010", nil)
		seedModerationItem(ctx, t, pool, userID, item2, t0.Add(time.Second), "2011", nil)

		actor := auth.Actor{UserID: userID, Role: auth.User, SessionIAT: 100, SessionEXP: 1000, TrustedIngress: true}
		store := NewInboxStore(pool)

		st1, err := store.MarkReadOwned(ctx, actor, item1)
		if err != nil {
			t.Fatalf("mark item1 err: %v", err)
		}
		st2, err := store.MarkReadOwned(ctx, actor, item2)
		if err != nil {
			t.Fatalf("mark item2 err: %v", err)
		}
		if st2.Version != 3 || st2.UnreadCount != 0 {
			t.Fatalf("unexpected st2: %+v", st2)
		}

		retry1, err := store.MarkReadOwned(ctx, actor, item1)
		if err != nil {
			t.Fatalf("retry item1 err: %v", err)
		}
		if !retry1.ReadAt.Equal(st1.ReadAt) || retry1.Version != 3 || retry1.UnreadCount != 0 {
			t.Fatalf("unexpected retry1 after item2 read: %+v", retry1)
		}
	})

	t.Run("lock_wait_sees_latest_committed_state_under_read_committed", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		userID, item1, item2 := uuid.New(), uuid.New(), uuid.New()
		seedRecipientState(ctx, t, pool, userID, 1)
		t0 := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
		seedModerationItem(ctx, t, pool, userID, item1, t0, "3001", nil)
		blockerTx, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer rollback(blockerTx)
		if _, err := lockRecipientState(ctx, blockerTx, userID); err != nil {
			t.Fatal(err)
		}

		waiterPID := make(chan uint32, 1)
		waiterStore := &InboxStore{Pool: pool, beginTx: func(ctx context.Context, opts pgx.TxOptions) (readTx, error) {
			tx, err := pool.BeginTx(ctx, opts)
			if err != nil {
				return nil, err
			}
			// QueryRow runs immediately after this returns: no application gate
			// postpones the actual PostgreSQL SELECT ... FOR UPDATE.
			waiterPID <- tx.Conn().PgConn().PID()
			return tx, nil
		}}
		actor := auth.Actor{UserID: userID, Role: auth.User, SessionIAT: 100, SessionEXP: 1000, TrustedIngress: true}
		result := startInboxTask(t, ctx, func(ctx context.Context) inboxReadResult {
			state, err := waiterStore.MarkReadOwned(ctx, actor, item1)
			return inboxReadResult{state, err}
		})
		pid := awaitInboxValue(t, ctx, waiterPID)
		awaitInboxLock(t, ctx, pool, blockerTx.Conn().PgConn().PID(), pid)
		select {
		case got := <-result:
			t.Fatalf("waiter returned while PostgreSQL blocker holds lock: %+v", got)
		default:
		}

		committedReadAt := t0.Add(5 * time.Second)
		if _, err := blockerTx.Exec(ctx, `UPDATE inbox_items SET read_at=$1 WHERE id=$2`, committedReadAt, item1.String()); err != nil {
			t.Fatal(err)
		}
		seedModerationItemTx(ctx, t, blockerTx, userID, item2, t0.Add(time.Minute), "3002", nil)
		if _, err := blockerTx.Exec(ctx, `UPDATE recipient_state SET version=version+2 WHERE recipient_id=$1`, userID.String()); err != nil {
			t.Fatal(err)
		}
		if err := blockerTx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		got := awaitInboxValue(t, ctx, result)
		if got.err != nil {
			t.Fatal(got.err)
		}
		if !got.state.ReadAt.Equal(committedReadAt) || got.state.Version != 3 || got.state.UnreadCount != 1 {
			t.Fatalf("lock-wait did not observe latest committed state: %+v", got.state)
		}
		retry, err := NewInboxStore(pool).MarkReadOwned(ctx, actor, item1)
		if err != nil || !retry.ReadAt.Equal(committedReadAt) || retry.Version != 3 || retry.UnreadCount != 1 {
			t.Fatalf("retry changed original read_at/version/count: %+v, %v", retry, err)
		}
	})

	t.Run("cancel_while_waiting_for_recipient_lock_leaves_no_mutation", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		userID, itemID := uuid.New(), uuid.New()
		seedRecipientState(ctx, t, pool, userID, 1)
		seedModerationItem(ctx, t, pool, userID, itemID, time.Date(2026, 12, 8, 10, 15, 0, 0, time.UTC), "3010", nil)
		blocker, err := pool.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		defer rollback(blocker)
		if _, err := lockRecipientState(ctx, blocker, userID); err != nil {
			t.Fatal(err)
		}
		cancelCtx, cancelRead := context.WithCancel(ctx)
		defer cancelRead()
		waiterPID := make(chan uint32, 1)
		store := &InboxStore{Pool: pool, beginTx: func(ctx context.Context, opts pgx.TxOptions) (readTx, error) {
			tx, err := pool.BeginTx(ctx, opts)
			if err != nil {
				return nil, err
			}
			waiterPID <- tx.Conn().PgConn().PID()
			return tx, nil
		}}
		actor := auth.Actor{UserID: userID, Role: auth.User, SessionIAT: 100, SessionEXP: 1000, TrustedIngress: true}
		result := startInboxTask(t, cancelCtx, func(ctx context.Context) inboxReadResult {
			state, err := store.MarkReadOwned(ctx, actor, itemID)
			return inboxReadResult{state, err}
		})
		awaitInboxLock(t, ctx, pool, blocker.Conn().PgConn().PID(), awaitInboxValue(t, ctx, waiterPID))
		cancelRead()
		got := awaitInboxValue(t, ctx, result)
		if !errors.Is(got.err, domain.ErrUnavailable) || got.state != (entity.ReadState{}) {
			t.Fatalf("cancelled lock wait returned %+v", got)
		}
		if err := blocker.Rollback(ctx); err != nil {
			t.Fatal(err)
		}
		var version int64
		var readAt pgtype.Timestamptz
		if err := pool.QueryRow(ctx, `SELECT s.version,i.read_at FROM recipient_state s JOIN inbox_items i ON i.recipient_id=s.recipient_id WHERE i.id=$1`, itemID.String()).Scan(&version, &readAt); err != nil {
			t.Fatal(err)
		}
		if version != 1 || readAt.Valid {
			t.Fatalf("cancelled waiter mutated state: %d %v", version, readAt)
		}
		retry, err := NewInboxStore(pool).MarkReadOwned(ctx, actor, itemID)
		if err != nil || retry.ReadAt.IsZero() || retry.Version != 2 || retry.UnreadCount != 0 {
			t.Fatalf("retry after cancellation: %+v, %v", retry, err)
		}
	})

	t.Run("concurrent_same_item_reads_retain_first_read_at_and_bump_once", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		userID := uuid.New()
		seedRecipientState(ctx, t, pool, userID, 1)
		item1 := uuid.New()
		item2 := uuid.New()
		t0 := time.Date(2026, 12, 8, 10, 30, 0, 0, time.UTC)
		seedModerationItem(ctx, t, pool, userID, item1, t0, "4001", nil)
		seedModerationItem(ctx, t, pool, userID, item2, t0.Add(time.Second), "4002", nil)

		const workers = 8
		actor := auth.Actor{UserID: userID, Role: auth.User, SessionIAT: 100, SessionEXP: 1000, TrustedIngress: true}
		store := NewInboxStore(pool)

		start := make(chan struct{})
		results := make([]<-chan inboxReadResult, workers)
		for i := range results {
			results[i] = startInboxTask(t, ctx, func(ctx context.Context) inboxReadResult {
				select {
				case <-start:
				case <-ctx.Done():
					return inboxReadResult{err: ctx.Err()}
				}
				state, err := store.MarkReadOwned(ctx, actor, item1)
				return inboxReadResult{state, err}
			})
		}
		close(start)
		var firstReadAt time.Time
		for i, result := range results {
			got := awaitInboxValue(t, ctx, result)
			if got.err != nil {
				t.Fatalf("worker %d err: %v", i, got.err)
			}
			if i == 0 {
				firstReadAt = got.state.ReadAt
			}
			if firstReadAt.IsZero() || !got.state.ReadAt.Equal(firstReadAt) || got.state.Version != 2 || got.state.UnreadCount != 1 {
				t.Fatalf("worker %d unexpected state: %+v", i, got.state)
			}
		}
	})

	t.Run("concurrent_different_item_reads_serialize_without_lost_increments", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		userID := uuid.New()
		seedRecipientState(ctx, t, pool, userID, 1)
		items := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
		t0 := time.Date(2026, 12, 8, 11, 0, 0, 0, time.UTC)
		for i, id := range items {
			seedModerationItem(ctx, t, pool, userID, id, t0.Add(time.Duration(i)*time.Second), "5001", nil)
		}

		actor := auth.Actor{UserID: userID, Role: auth.User, SessionIAT: 100, SessionEXP: 1000, TrustedIngress: true}
		store := NewInboxStore(pool)

		start := make(chan struct{})
		results := make([]<-chan inboxReadResult, len(items))
		for i, id := range items {
			results[i] = startInboxTask(t, ctx, func(ctx context.Context) inboxReadResult {
				select {
				case <-start:
				case <-ctx.Done():
					return inboxReadResult{err: ctx.Err()}
				}
				state, err := store.MarkReadOwned(ctx, actor, id)
				return inboxReadResult{state, err}
			})
		}
		close(start)
		seenVersions := make(map[int64]int64, len(items))
		for i, result := range results {
			got := awaitInboxValue(t, ctx, result)
			if got.err != nil {
				t.Fatalf("item %d err: %v", i, got.err)
			}
			seenVersions[got.state.Version] = got.state.UnreadCount
		}
		if len(seenVersions) != 3 || seenVersions[2] != 2 || seenVersions[3] != 1 || seenVersions[4] != 0 {
			t.Fatalf("non-serializable version/unread pairs across concurrent reads: %v", seenVersions)
		}

		var dbVersion int64
		if err := pool.QueryRow(ctx, `SELECT version FROM recipient_state WHERE recipient_id=$1`, userID.String()).Scan(&dbVersion); err != nil {
			t.Fatal(err)
		}
		if dbVersion != 4 {
			t.Fatalf("db version = %d, want 4", dbVersion)
		}
	})

	t.Run("hidden_digest_and_foreign_staff_return_not_found_without_mutation", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		userID := uuid.New()
		staffID := uuid.New()
		seedRecipientState(ctx, t, pool, userID, 1)
		seedRecipientState(ctx, t, pool, staffID, 5)

		modItemID := uuid.New()
		digestID := uuid.New()
		t0 := time.Date(2026, 12, 8, 11, 30, 0, 0, time.UTC)
		seedModerationItem(ctx, t, pool, userID, modItemID, t0, "6001", nil)
		seedDigestItem(ctx, t, pool, userID, digestID, t0.Add(time.Minute), time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC))

		store := NewInboxStore(pool)
		userActor := auth.Actor{UserID: userID, Role: auth.User, SessionIAT: 100, SessionEXP: 1000, TrustedIngress: true}
		staffActor := auth.Actor{UserID: staffID, Role: auth.Admin, SessionIAT: 100, SessionEXP: 1000, TrustedIngress: true}

		if _, err := store.MarkReadOwned(ctx, userActor, digestID); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("user on hidden digest err = %v, want domain.ErrNotFound", err)
		}
		if _, err := store.MarkReadOwned(ctx, staffActor, modItemID); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("staff on foreign item err = %v, want domain.ErrNotFound", err)
		}

		var userVer, staffVer int64
		if err := pool.QueryRow(ctx, `SELECT version FROM recipient_state WHERE recipient_id=$1`, userID.String()).Scan(&userVer); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT version FROM recipient_state WHERE recipient_id=$1`, staffID.String()).Scan(&staffVer); err != nil {
			t.Fatal(err)
		}
		if userVer != 1 || staffVer != 5 {
			t.Fatalf("versions mutated on denied reads: user=%d staff=%d", userVer, staffVer)
		}

		// Moderator role on own digest succeeds and counts both items.
		modActor := userActor
		modActor.Role = auth.Moderator
		st, err := store.MarkReadOwned(ctx, modActor, digestID)
		if err != nil {
			t.Fatalf("moderator on own digest err: %v", err)
		}
		if st.Version != 2 || st.UnreadCount != 1 {
			t.Fatalf("unexpected moderator digest ReadState: %+v", st)
		}
	})

	t.Run("rollback_and_cancellation_leave_read_and_version_atomic", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		userID := uuid.New()
		seedRecipientState(ctx, t, pool, userID, 1)
		item1 := uuid.New()
		seedModerationItem(ctx, t, pool, userID, item1, time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC), "7001", nil)

		actor := auth.Actor{UserID: userID, Role: auth.User, SessionIAT: 100, SessionEXP: 1000, TrustedIngress: true}
		cancelCtx, cancelRead := context.WithCancel(ctx)
		defer cancelRead()

		failingStore := &InboxStore{
			Pool: pool,
			beginTx: func(ctx context.Context, opts pgx.TxOptions) (readTx, error) {
				tx, err := pool.BeginTx(ctx, opts)
				if err != nil {
					return nil, err
				}
				return &cancelBeforeCommitTx{
					Tx:     tx,
					cancel: cancelRead,
				}, nil
			},
		}

		if _, err := failingStore.MarkReadOwned(cancelCtx, actor, item1); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("canceled before commit err = %v, want domain.ErrUnavailable", err)
		}
		if !errors.Is(cancelCtx.Err(), context.Canceled) {
			t.Fatal("cancellation seam was not reached before COMMIT")
		}

		var dbVersion int64
		var dbReadAt pgtype.Timestamptz
		if err := pool.QueryRow(ctx, `SELECT version FROM recipient_state WHERE recipient_id=$1`, userID.String()).Scan(&dbVersion); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `SELECT read_at FROM inbox_items WHERE id=$1`, item1.String()).Scan(&dbReadAt); err != nil {
			t.Fatal(err)
		}
		if dbVersion != 1 || dbReadAt.Valid {
			t.Fatalf("rollback failed atomicity: version=%d read_at=%v", dbVersion, dbReadAt)
		}
	})

	t.Run("uncertain_commit_recovers_durably_on_retry", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		userID := uuid.New()
		seedRecipientState(ctx, t, pool, userID, 1)
		item1 := uuid.New()
		seedModerationItem(ctx, t, pool, userID, item1, time.Date(2026, 12, 8, 12, 30, 0, 0, time.UTC), "8001", nil)

		actor := auth.Actor{UserID: userID, Role: auth.User, SessionIAT: 100, SessionEXP: 1000, TrustedIngress: true}
		var committedTx *uncertainCommitTx
		uncertainStore := &InboxStore{
			Pool: pool,
			beginTx: func(ctx context.Context, opts pgx.TxOptions) (readTx, error) {
				tx, err := pool.BeginTx(ctx, opts)
				if err != nil {
					return nil, err
				}
				committedTx = &uncertainCommitTx{Tx: tx}
				return committedTx, nil
			},
		}

		if _, err := uncertainStore.MarkReadOwned(ctx, actor, item1); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("uncertain commit err = %v, want domain.ErrUnavailable", err)
		}

		if committedTx == nil || !committedTx.committed {
			t.Fatal("uncertainty must be injected only after an actual successful COMMIT")
		}
		var durableVersion int64
		var durableReadAt time.Time
		if err := pool.QueryRow(ctx, `SELECT s.version,i.read_at FROM recipient_state s JOIN inbox_items i ON i.recipient_id=s.recipient_id WHERE i.id=$1`, item1.String()).Scan(&durableVersion, &durableReadAt); err != nil {
			t.Fatal(err)
		}
		if durableVersion != 2 || durableReadAt.IsZero() {
			t.Fatalf("expected durable transition before retry: %d %v", durableVersion, durableReadAt)
		}

		// Retry against normal store recovers the durably committed read_at without bumping version a second time.
		recovered, err := NewInboxStore(pool).MarkReadOwned(ctx, actor, item1)
		if err != nil {
			t.Fatalf("retry after uncertain commit err: %v", err)
		}
		if !recovered.ReadAt.Equal(durableReadAt) || recovered.Version != 2 || recovered.UnreadCount != 0 {
			t.Fatalf("unexpected recovered state: %+v", recovered)
		}
	})
}

type cancelBeforeCommitTx struct {
	pgx.Tx
	cancel context.CancelFunc
}

func (c *cancelBeforeCommitTx) Commit(ctx context.Context) error {
	c.cancel()
	// Do not dispatch COMMIT with a cancelled context: transport timing would
	// make rollback versus durable commit nondeterministic. The store must roll back.
	return ctx.Err()
}

type uncertainCommitTx struct {
	pgx.Tx
	committed bool
}

func (u *uncertainCommitTx) Commit(ctx context.Context) error {
	if err := u.Tx.Commit(ctx); err != nil {
		return err
	}
	u.committed = true
	return errors.New("simulated lost reply after durable commit")
}

type inboxReadResult struct {
	state entity.ReadState
	err   error
}

// Observe the server's blocking graph while the blocker is still uncommitted.
// The same runtime role owns both backends; no privileged monitoring role is needed.
func awaitInboxLock(t *testing.T, ctx context.Context, pool *pgxpool.Pool, blocker, waiter uint32) {
	t.Helper()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		var blocked bool
		if err := pool.QueryRow(ctx, `SELECT $1::integer = ANY(pg_blocking_pids($2::integer))`, int32(blocker), int32(waiter)).Scan(&blocked); err != nil {
			t.Fatal(err)
		}
		if blocked {
			return
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			t.Fatalf("no PostgreSQL lock contention observed: %v", ctx.Err())
		}
	}
}
