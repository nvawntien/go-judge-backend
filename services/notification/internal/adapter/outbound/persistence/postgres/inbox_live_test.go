package postgres

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
)

func TestInboxSnapshotConsistency(t *testing.T) {
	ctx, pool := invariantPool(t, false)

	t.Run("missing_recipient_state_returns_version_zero_without_write", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		userID := uuid.New()
		actor := auth.Actor{
			UserID:         userID,
			Role:           auth.User,
			SessionIAT:     100,
			SessionEXP:     1000,
			TrustedIngress: true,
		}
		store := NewInboxStore(pool)

		snap, err := store.ListOwned(ctx, actor, 1, 20)
		if err != nil {
			t.Fatalf("ListOwned err: %v", err)
		}
		if len(snap.Items) != 0 || snap.Total != 0 || snap.UnreadCount != 0 || snap.Version != 0 {
			t.Fatalf("unexpected empty snapshot: %+v", snap)
		}
		countSnap, err := store.CountUnread(ctx, actor)
		if err != nil {
			t.Fatalf("CountUnread err: %v", err)
		}
		if countSnap.UnreadCount != 0 || countSnap.Version != 0 {
			t.Fatalf("unexpected count snapshot: %+v", countSnap)
		}

		var rows int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM recipient_state WHERE recipient_id=$1`, userID.String()).Scan(&rows); err != nil {
			t.Fatalf("count recipient_state: %v", err)
		}
		if rows != 0 {
			t.Fatalf("GET created %d recipient_state row(s), want 0", rows)
		}
	})

	t.Run("ordering_digest_visibility_and_maxint64_values", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		userID := uuid.New()
		otherUserID := uuid.New()
		seedRecipientState(ctx, t, pool, userID, math.MaxInt64)
		seedRecipientState(ctx, t, pool, otherUserID, 1)

		tiedTime := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
		olderTime := tiedTime.Add(-time.Minute)
		lowID := uuid.MustParse("00000000-0000-4000-8000-000000000001")
		highID := uuid.MustParse("ffffffff-ffff-4fff-8fff-ffffffffffff")
		olderID := uuid.New()
		digestID := uuid.New()
		foreignID := uuid.New()

		seedModerationItem(ctx, t, pool, userID, lowID, tiedTime, "9223372036854775807", nil)
		seedModerationItem(ctx, t, pool, userID, highID, tiedTime, "42", &tiedTime)
		seedModerationItem(ctx, t, pool, userID, olderID, olderTime, "7", nil)
		seedDigestItem(ctx, t, pool, userID, digestID, tiedTime.Add(time.Minute), time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC))
		seedModerationItem(ctx, t, pool, otherUserID, foreignID, tiedTime.Add(2*time.Minute), "999", nil)

		store := NewInboxStore(pool)
		userActor := auth.Actor{UserID: userID, Role: auth.User, SessionIAT: 100, SessionEXP: 1000, TrustedIngress: true}
		userSnap, err := store.ListOwned(ctx, userActor, 1, 10)
		if err != nil {
			t.Fatalf("ListOwned user err: %v", err)
		}
		if userSnap.Version != math.MaxInt64 || userSnap.Total != 3 || userSnap.UnreadCount != 2 || len(userSnap.Items) != 3 {
			t.Fatalf("unexpected user snapshot: %+v", userSnap)
		}
		if userSnap.Items[0].ID != highID || userSnap.Items[1].ID != lowID || userSnap.Items[2].ID != olderID {
			t.Fatalf("unexpected tie-broken order: got [%s, %s, %s]", userSnap.Items[0].ID, userSnap.Items[1].ID, userSnap.Items[2].ID)
		}
		if userSnap.Items[1].Reference.Subject != "9223372036854775807" {
			t.Fatalf("lost precision on subject >2^53: %q", userSnap.Items[1].Reference.Subject)
		}

		modActor := userActor
		modActor.Role = auth.Moderator
		modSnap, err := store.ListOwned(ctx, modActor, 1, 10)
		if err != nil {
			t.Fatalf("ListOwned moderator err: %v", err)
		}
		if modSnap.Total != 4 || modSnap.UnreadCount != 3 || len(modSnap.Items) != 4 || modSnap.Items[0].ID != digestID {
			t.Fatalf("unexpected moderator snapshot: %+v", modSnap)
		}
		for i, wantIDs := range [][]uuid.UUID{{highID, lowID}, {olderID}, {}} {
			page, err := store.ListOwned(ctx, userActor, i+1, 2)
			if err != nil {
				t.Fatal(err)
			}
			if page.Total != 3 || page.UnreadCount != 2 || page.Version != math.MaxInt64 || page.Page != i+1 || page.Limit != 2 || page.Items == nil || len(page.Items) != len(wantIDs) {
				t.Fatalf("page %d lost filtered snapshot metadata: %+v", i+1, page)
			}
			for j, wantID := range wantIDs {
				if page.Items[j].ID != wantID {
					t.Fatalf("page %d item %d = %s, want %s", i+1, j, page.Items[j].ID, wantID)
				}
			}
		}
		for _, actor := range []auth.Actor{userActor, modActor} {
			wantUnread := int64(2)
			if actor.Role == auth.Moderator {
				wantUnread = 3
			}
			count, err := store.CountUnread(ctx, actor)
			if err != nil || count.Version != math.MaxInt64 || count.UnreadCount != wantUnread {
				t.Fatalf("%s count predicate/version mismatch: %+v, %v", actor.Role, count, err)
			}
		}
	})

	for _, operation := range []string{"list", "count"} {
		for _, mutation := range []string{"insert", "read"} {
			t.Run("repeatable_read_"+operation+"_during_"+mutation, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
				defer cancel()
				userID, firstID, secondID := uuid.New(), uuid.New(), uuid.New()
				seedRecipientState(ctx, t, pool, userID, 1)
				t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
				seedModerationItem(ctx, t, pool, userID, firstID, t0, "101", nil)

				snapshotStarted, writerDone := make(chan struct{}), make(chan struct{})
				store := &InboxStore{Pool: pool, beginTx: func(ctx context.Context, opts pgx.TxOptions) (readTx, error) {
					tx, err := pool.BeginTx(ctx, opts)
					if err != nil {
						return nil, err
					}
					return &pausingReadTx{Tx: tx, onSecondQuery: func(ctx context.Context) {
						close(snapshotStarted)
						select {
						case <-writerDone:
						case <-ctx.Done():
						}
					}}, nil
				}}
				actor := auth.Actor{UserID: userID, Role: auth.User, SessionIAT: 100, SessionEXP: 1000, TrustedIngress: true}
				read := func(ctx context.Context, store *InboxStore) (entity.Snapshot, error) {
					if operation == "count" {
						return store.CountUnread(ctx, actor)
					}
					return store.ListOwned(ctx, actor, 1, 20)
				}
				result := startInboxTask(t, ctx, func(ctx context.Context) inboxSnapshotResult {
					snap, err := read(ctx, store)
					return inboxSnapshotResult{snap, err}
				})
				awaitInboxValue(t, ctx, snapshotStarted)

				// One writer transaction locks the recipient BEFORE inserting/reading,
				// and commits the item mutation and version increment together.
				tx, err := pool.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				defer rollback(tx)
				if _, err := lockRecipientState(ctx, tx, userID); err != nil {
					t.Fatal(err)
				}
				wantUnread := int64(0)
				if mutation == "insert" {
					seedModerationItemTx(ctx, t, tx, userID, secondID, t0.Add(time.Second), "102", nil)
					wantUnread = 2
				} else if _, err := tx.Exec(ctx, `UPDATE inbox_items SET read_at=$1 WHERE id=$2`, t0.Add(2*time.Second), firstID.String()); err != nil {
					t.Fatal(err)
				}
				if _, err := tx.Exec(ctx, `UPDATE recipient_state SET version=version+1 WHERE recipient_id=$1`, userID.String()); err != nil {
					t.Fatal(err)
				}
				if err := tx.Commit(ctx); err != nil {
					t.Fatal(err)
				}
				close(writerDone)
				got := awaitInboxValue(t, ctx, result)
				if got.err != nil {
					t.Fatal(got.err)
				}
				if got.snap.Version != 1 || got.snap.UnreadCount != 1 {
					t.Fatalf("snapshot mixed concurrent writes: %+v", got.snap)
				}
				if operation == "list" && (got.snap.Total != 1 || got.snap.Page != 1 || got.snap.Limit != 20 || len(got.snap.Items) != 1 || got.snap.Items[0].ID != firstID || got.snap.Items[0].ReadAt != nil) {
					t.Fatalf("list mixed concurrent writes: %+v", got.snap)
				}
				after, err := read(ctx, NewInboxStore(pool))
				if err != nil {
					t.Fatal(err)
				}
				if after.Version != 2 || after.UnreadCount != wantUnread {
					t.Fatalf("post-commit snapshot: %+v", after)
				}
				if operation == "list" {
					if mutation == "insert" && (after.Total != 2 || len(after.Items) != 2 || after.Items[0].ID != secondID) {
						t.Fatalf("post-insert list: %+v", after)
					}
					if mutation == "read" && (after.Total != 1 || len(after.Items) != 1 || after.Items[0].ReadAt == nil || !after.Items[0].ReadAt.Equal(t0.Add(2*time.Second))) {
						t.Fatalf("post-read list: %+v", after)
					}
				}
			})
		}
	}
}

type pausingReadTx struct {
	pgx.Tx
	calls         int
	onSecondQuery func(context.Context)
}

func (p *pausingReadTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	p.calls++
	if p.calls == 2 && p.onSecondQuery != nil {
		p.onSecondQuery(ctx)
	}
	return p.Tx.QueryRow(ctx, sql, args...)
}

func seedRecipientState(ctx context.Context, t *testing.T, pool *pgxpool.Pool, userID uuid.UUID, version int64) {
	t.Helper()
	if _, err := pool.Exec(ctx, `INSERT INTO recipient_state(recipient_id,version) VALUES($1,$2)`, userID.String(), version); err != nil {
		t.Fatalf("seed recipient_state: %v", err)
	}
}

func seedModerationItem(ctx context.Context, t *testing.T, pool *pgxpool.Pool, userID, inboxID uuid.UUID, createdAt time.Time, subject string, readAt *time.Time) {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)

	seedModerationItemTx(ctx, t, tx, userID, inboxID, createdAt, subject, readAt)
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit moderation seed: %v", err)
	}
}

// Caller owns the transaction and, for concurrent writes, the recipient lock/version bump.
func seedModerationItemTx(ctx context.Context, t *testing.T, tx pgx.Tx, userID, inboxID uuid.UUID, createdAt time.Time, subject string, readAt *time.Time) {
	t.Helper()

	eventID := uuid.New()
	if _, err := tx.Exec(ctx, `INSERT INTO event_receipts(source,event_id,event_type,subject,known_digest,occurred_at,received_at) VALUES('astracode/problem-service',$1,'astracode.problem.moderation-decided.v1',$2,$3,$4,$4)`, eventID.String(), subject, make([]byte, 32), createdAt); err != nil {
		t.Fatalf("seed event_receipts: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO effect_receipts(source,event_id,recipient_id,effect_kind,target_id) VALUES('astracode/problem-service',$1,$2,'in_app',$3)`, eventID.String(), userID.String(), inboxID.String()); err != nil {
		t.Fatalf("seed effect_receipts: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,read_at,source,event_id,fact_recipient,effect_kind,content_kind,content_id,review_id,decision_id,reason_category) VALUES($1,$2,'moderation_rejected',$3,$4,$4,$5,'astracode/problem-service',$6,$2,'in_app','problem',$7,$8,$9,'quality')`, inboxID.String(), userID.String(), fmt.Sprintf("fact:%s:%s", eventID.String(), inboxID.String()), createdAt, readAt, eventID.String(), subject, uuid.New().String(), uuid.New().String()); err != nil {
		t.Fatalf("seed moderation inbox_items: %v", err)
	}
}

func seedDigestItem(ctx context.Context, t *testing.T, pool *pgxpool.Pool, userID, inboxID uuid.UUID, createdAt time.Time, batchDate time.Time) {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer rollback(tx)

	dueAt := time.Date(batchDate.Year(), batchDate.Month(), batchDate.Day(), 2, 0, 0, 0, time.UTC)
	cutoffAt := dueAt.Add(15 * time.Minute)
	if _, err := tx.Exec(ctx, `INSERT INTO digest_batches(batch_date,due_at,cutoff_at,problem_snapshot,directory_snapshot,problem_count,quiz_count,status) VALUES($1,$2,$3,$4,$5,1,0,'snapshots_complete') ON CONFLICT DO NOTHING`, batchDate, dueAt, cutoffAt, uuid.New().String(), uuid.New().String()); err != nil {
		t.Fatalf("seed digest_batches: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO digest_recipients(batch_date,recipient_id,inbox_id,status) VALUES($1,$2,$3,'committed')`, batchDate, userID.String(), inboxID.String()); err != nil {
		t.Fatalf("seed digest_recipients: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO inbox_items(id,recipient_id,kind,effect_key,occurred_at,created_at,batch_date,digest_recipient,problem_count,quiz_count) VALUES($1,$2,'moderator_digest',$3,$4,$4,$5,$2,1,0)`, inboxID.String(), userID.String(), fmt.Sprintf("digest:%s:%s", batchDate.Format("2006-01-02"), userID.String()), createdAt, batchDate); err != nil {
		t.Fatalf("seed digest inbox_items: %v", err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit digest seed: %v", err)
	}
}

type inboxSnapshotResult struct {
	snap entity.Snapshot
	err  error
}

// Every asynchronous operation has cancellation, a buffered result, and a cleanup
// join registered before the caller can fail. Parent pool cleanup runs afterwards.
func startInboxTask[T any](t *testing.T, parent context.Context, run func(context.Context) T) <-chan T {
	t.Helper()
	ctx, cancel := context.WithTimeout(parent, 5*time.Second)
	result, done := make(chan T, 1), make(chan struct{})
	go func() {
		defer close(done)
		result <- run(ctx)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("Inbox worker did not stop during bounded cleanup")
		}
	})
	return result
}

func awaitInboxValue[T any](t *testing.T, ctx context.Context, values <-chan T) T {
	t.Helper()
	select {
	case value := <-values:
		return value
	case <-ctx.Done():
		t.Fatalf("Inbox synchronization deadline: %v", ctx.Err())
		var zero T
		return zero
	}
}

func TestInboxWorkerCleanup(t *testing.T) {
	t.Run("cancel_gate_wait_on_early_return", func(t *testing.T) {
		stopped := make(chan struct{})
		t.Run("worker", func(t *testing.T) {
			startInboxTask(t, context.Background(), func(ctx context.Context) error {
				defer close(stopped)
				select {
				case <-make(chan struct{}): // writer never finishes on this failure path
				case <-ctx.Done():
				}
				return ctx.Err()
			})
			// Return without releasing a writer gate or consuming a result.
		})
		select {
		case <-stopped:
		default:
			t.Fatal("cleanup left worker waiting on writer gate")
		}
	})
	t.Run("unconsumed_result_does_not_block_join", func(t *testing.T) {
		t.Run("worker", func(t *testing.T) {
			startInboxTask(t, context.Background(), func(context.Context) int { return 1 })
		})
	})
}
