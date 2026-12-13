package postgres

import (
	"context"
	"errors"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
)

// Compile-time guard for the A01 read/list subset of outbound.InboxStore.
var _ interface {
	ListOwned(context.Context, auth.Actor, int, int) (entity.Snapshot, error)
	CountUnread(context.Context, auth.Actor) (entity.Snapshot, error)
} = (*InboxStore)(nil)

type recordedQuery struct {
	sql  string
	args []any
}

type fakeReadTx struct {
	queries    []recordedQuery
	queryRowFn func(ctx context.Context, sql string, args ...any) pgx.Row
	queryFn    func(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	commitErr  error
	committed  bool
	rolledBack bool
}

func (f *fakeReadTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	f.queries = append(f.queries, recordedQuery{sql: sql, args: args})
	if f.queryRowFn != nil {
		return f.queryRowFn(ctx, sql, args...)
	}
	return stubRow{scanFn: func(...any) error { return errors.New("unexpected QueryRow") }}
}

func (f *fakeReadTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	f.queries = append(f.queries, recordedQuery{sql: sql, args: args})
	if f.queryFn != nil {
		return f.queryFn(ctx, sql, args...)
	}
	return nil, errors.New("unexpected Query")
}

func (f *fakeReadTx) Commit(context.Context) error {
	f.committed = true
	return f.commitErr
}

func (f *fakeReadTx) Rollback(context.Context) error {
	f.rolledBack = true
	return nil
}

type fakeRows struct {
	data    [][]any
	idx     int
	rowsErr error
	closed  bool
}

func (r *fakeRows) Close()                                       { r.closed = true }
func (r *fakeRows) Err() error                                   { return r.rowsErr }
func (r *fakeRows) CommandTag() pgconn.CommandTag                { return pgconn.CommandTag{} }
func (r *fakeRows) FieldDescriptions() []pgconn.FieldDescription { return nil }
func (r *fakeRows) RawValues() [][]byte                          { return nil }
func (r *fakeRows) Conn() *pgx.Conn                              { return nil }
func (r *fakeRows) Values() ([]any, error)                       { return nil, nil }

func (r *fakeRows) Next() bool {
	if r.idx >= len(r.data) {
		return false
	}
	r.idx++
	return true
}

func (r *fakeRows) Scan(dest ...any) error {
	row := r.data[r.idx-1]
	if len(dest) != len(row) {
		return errors.New("column count mismatch")
	}
	for i := range dest {
		if err := assignScan(dest[i], row[i]); err != nil {
			return err
		}
	}
	return nil
}

func assignScan(dst, val any) error {
	switch d := dst.(type) {
	case *string:
		s, ok := val.(string)
		if !ok {
			return errors.New("expected string")
		}
		*d = s
	case *time.Time:
		t, ok := val.(time.Time)
		if !ok {
			return errors.New("expected time.Time")
		}
		*d = t
	case *pgtype.UUID:
		if val == nil {
			*d = pgtype.UUID{}
			return nil
		}
		u, ok := val.(uuid.UUID)
		if !ok {
			return errors.New("expected uuid.UUID")
		}
		*d = pgtype.UUID{Bytes: u, Valid: true}
	case *pgtype.Text:
		if val == nil {
			*d = pgtype.Text{}
			return nil
		}
		s, ok := val.(string)
		if !ok {
			return errors.New("expected string")
		}
		*d = pgtype.Text{String: s, Valid: true}
	case *pgtype.Int8:
		if val == nil {
			*d = pgtype.Int8{}
			return nil
		}
		n, ok := val.(int64)
		if !ok {
			return errors.New("expected int64")
		}
		*d = pgtype.Int8{Int64: n, Valid: true}
	case *pgtype.Timestamptz:
		if val == nil {
			*d = pgtype.Timestamptz{}
			return nil
		}
		t, ok := val.(time.Time)
		if !ok {
			return errors.New("expected time.Time")
		}
		*d = pgtype.Timestamptz{Time: t, Valid: true}
	case *pgtype.Date:
		if val == nil {
			*d = pgtype.Date{}
			return nil
		}
		t, ok := val.(time.Time)
		if !ok {
			return errors.New("expected time.Time")
		}
		*d = pgtype.Date{Time: t, Valid: true}
	default:
		return errors.New("unsupported dest type")
	}
	return nil
}

func validTestActor(role auth.Role) auth.Actor {
	return auth.Actor{
		UserID:         uuid.MustParse("11111111-1111-4111-8111-111111111111"),
		Role:           role,
		SessionIAT:     100,
		SessionEXP:     1000,
		TrustedIngress: true,
	}
}

func TestInboxStoreValidationBeforeSQL(t *testing.T) {
	ctx := context.Background()
	store := &InboxStore{
		beginTx: func(context.Context, pgx.TxOptions) (readTx, error) {
			t.Fatal("BeginTx must not be called on invalid actor or pagination")
			return nil, nil
		},
	}

	t.Run("rejects_unauthenticated_actor", func(t *testing.T) {
		for _, actor := range []auth.Actor{
			{},
			{UserID: uuid.New(), Role: auth.User, TrustedIngress: false},
			{UserID: uuid.Nil, Role: auth.User, TrustedIngress: true},
		} {
			if _, err := store.ListOwned(ctx, actor, 1, 20); !errors.Is(err, domain.ErrUnauthenticated) {
				t.Fatalf("ListOwned err = %v, want domain.ErrUnauthenticated", err)
			}
			if _, err := store.CountUnread(ctx, actor); !errors.Is(err, domain.ErrUnauthenticated) {
				t.Fatalf("CountUnread err = %v, want domain.ErrUnauthenticated", err)
			}
		}
	})

	t.Run("rejects_unsupported_role", func(t *testing.T) {
		actor := validTestActor(auth.Role("contributor"))
		if _, err := store.ListOwned(ctx, actor, 1, 20); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("ListOwned err = %v, want domain.ErrForbidden", err)
		}
		if _, err := store.CountUnread(ctx, actor); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("CountUnread err = %v, want domain.ErrForbidden", err)
		}
	})

	t.Run("rejects_invalid_and_overflowing_pagination", func(t *testing.T) {
		actor := validTestActor(auth.User)
		cases := []struct {
			name        string
			page, limit int
		}{
			{"zero_page", 0, 20},
			{"negative_page", -1, 20},
			{"zero_limit", 1, 0},
			{"negative_limit", 1, -5},
			{"over_max_limit", 1, MaxPageLimit + 1},
			{"overflow_max_int_limit_2", math.MaxInt, 2},
			{"overflow_exact_boundary", math.MaxInt64/20 + 2, 20},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := store.ListOwned(ctx, actor, tc.page, tc.limit); !errors.Is(err, ErrInvalidPagination) {
					t.Fatalf("err = %v, want ErrInvalidPagination", err)
				}
			})
		}
	})
}

func TestInboxStoreRepeatableReadSnapshotAndMissingRecipient(t *testing.T) {
	ctx := context.Background()
	actor := validTestActor(auth.User)
	var gotOpts pgx.TxOptions
	tx := &fakeReadTx{
		queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
			if sql == queryRecipientVersionSQL {
				return stubRow{scanFn: func(...any) error { return pgx.ErrNoRows }}
			}
			return stubRow{scanFn: func(dest ...any) error {
				for _, d := range dest {
					*(d.(*int64)) = 0
				}
				return nil
			}}
		},
	}
	store := &InboxStore{
		beginTx: func(_ context.Context, opts pgx.TxOptions) (readTx, error) {
			gotOpts = opts
			return tx, nil
		},
	}

	snap, err := store.ListOwned(ctx, actor, 1, 20)
	if err != nil {
		t.Fatalf("ListOwned unexpected error: %v", err)
	}
	if gotOpts.IsoLevel != pgx.RepeatableRead || gotOpts.AccessMode != pgx.ReadOnly {
		t.Fatalf("TxOptions = %+v, want REPEATABLE READ + READ ONLY", gotOpts)
	}
	if !tx.committed {
		t.Fatal("expected committed transaction")
	}
	if snap.Items == nil || len(snap.Items) != 0 || snap.Total != 0 || snap.UnreadCount != 0 || snap.Version != 0 || snap.Page != 1 || snap.Limit != 20 {
		t.Fatalf("unexpected empty snapshot: %+v", snap)
	}
	if len(tx.queries) != 2 {
		t.Fatalf("expected 2 queries (version + counts) for empty inbox, got %d", len(tx.queries))
	}

	txCount := &fakeReadTx{
		queryRowFn: tx.queryRowFn,
	}
	store.beginTx = func(_ context.Context, opts pgx.TxOptions) (readTx, error) {
		gotOpts = opts
		return txCount, nil
	}
	countSnap, err := store.CountUnread(ctx, actor)
	if err != nil {
		t.Fatalf("CountUnread unexpected error: %v", err)
	}
	if gotOpts.IsoLevel != pgx.RepeatableRead || gotOpts.AccessMode != pgx.ReadOnly {
		t.Fatalf("CountUnread TxOptions = %+v, want REPEATABLE READ + READ ONLY", gotOpts)
	}
	if !txCount.committed || countSnap.UnreadCount != 0 || countSnap.Version != 0 {
		t.Fatalf("unexpected count snapshot: %+v", countSnap)
	}

	t.Run("page_beyond_total_returns_empty_items_with_snapshot_totals", func(t *testing.T) {
		txBeyond := &fakeReadTx{
			queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
				if sql == queryRecipientVersionSQL {
					return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*int64)) = 42; return nil }}
				}
				return stubRow{scanFn: func(dest ...any) error {
					*(dest[0].(*int64)) = 5
					*(dest[1].(*int64)) = 2
					return nil
				}}
			},
		}
		store.beginTx = func(context.Context, pgx.TxOptions) (readTx, error) { return txBeyond, nil }
		beyondSnap, err := store.ListOwned(ctx, actor, 2, 10)
		if err != nil {
			t.Fatalf("ListOwned beyond total err: %v", err)
		}
		if beyondSnap.Items == nil || len(beyondSnap.Items) != 0 || beyondSnap.Total != 5 || beyondSnap.UnreadCount != 2 || beyondSnap.Version != 42 || beyondSnap.Page != 2 || beyondSnap.Limit != 10 {
			t.Fatalf("unexpected beyond-total snapshot: %+v", beyondSnap)
		}
		if len(txBeyond.queries) != 2 {
			t.Fatalf("expected 2 queries when offset>=total, got %d", len(txBeyond.queries))
		}
	})
}

func TestInboxStoreMappingFilterAndMaxInt64Values(t *testing.T) {
	ctx := context.Background()
	userID := uuid.MustParse("11111111-1111-4111-8111-111111111111")
	reviewID := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	decisionID := uuid.MustParse("33333333-3333-4333-8333-333333333333")
	contestID := uuid.MustParse("44444444-4444-4444-8444-444444444444")
	item1ID := uuid.MustParse("55555555-5555-4555-8555-555555555555")
	item2ID := uuid.MustParse("66666666-6666-4666-8666-666666666666")
	item3ID := uuid.MustParse("77777777-7777-4777-8777-777777777777")
	item4ID := uuid.MustParse("88888888-8888-4888-8888-888888888888")
	item5ID := uuid.MustParse("99999999-9999-4999-8999-999999999999")
	item6ID := uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	quizSubject := "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
	t1 := time.Date(2026, 12, 6, 2, 0, 1, 0, time.UTC)
	t0 := time.Date(2026, 12, 6, 2, 0, 0, 0, time.UTC)
	readTime := time.Date(2026, 12, 6, 2, 5, 0, 0, time.UTC)
	startsAt := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	batchDate := time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC)

	for _, tc := range []struct {
		role          auth.Role
		wantIncDigest bool
	}{
		{auth.User, false},
		{auth.Moderator, true},
		{auth.Admin, true},
	} {
		t.Run("role_"+string(tc.role), func(t *testing.T) {
			actor := validTestActor(tc.role)
			rows := &fakeRows{
				data: [][]any{
					{
						item1ID, userID, string(entity.ModerationRejected), t0, t1, nil,
						"problem", "9223372036854775807", reviewID, decisionID, "quality",
						nil, nil, nil, nil, nil, nil,
					},
					{
						item2ID, userID, string(entity.ModeratorDigest), t0, t0, readTime,
						nil, nil, nil, nil, nil,
						nil, nil, nil, batchDate, int64(4), int64(2),
					},
					{
						item3ID, userID, string(entity.ContestStartingSoon), t0, t0, nil,
						nil, nil, nil, nil, nil,
						contestID, int64(9), startsAt, nil, nil, nil,
					},
					{
						item4ID, userID, string(entity.PrecheckFailed), t0, t0, nil,
						"problem", "1001", reviewID, nil, nil,
						nil, nil, nil, nil, nil, nil,
					},
					{
						item5ID, userID, string(entity.ModerationApproved), t0, t0, readTime,
						"quiz", quizSubject, reviewID, decisionID, nil,
						nil, nil, nil, nil, nil, nil,
					},
					{
						item6ID, userID, string(entity.ModerationChangesRequested), t0, t0, nil,
						"problem", "1002", reviewID, decisionID, nil,
						nil, nil, nil, nil, nil, nil,
					},
				},
			}
			tx := &fakeReadTx{
				queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
					if sql == queryRecipientVersionSQL {
						return stubRow{scanFn: func(dest ...any) error {
							*(dest[0].(*int64)) = math.MaxInt64
							return nil
						}}
					}
					return stubRow{scanFn: func(dest ...any) error {
						*(dest[0].(*int64)) = 6
						*(dest[1].(*int64)) = 4
						return nil
					}}
				},
				queryFn: func(context.Context, string, ...any) (pgx.Rows, error) {
					return rows, nil
				},
			}
			store := &InboxStore{
				beginTx: func(context.Context, pgx.TxOptions) (readTx, error) { return tx, nil },
			}

			snap, err := store.ListOwned(ctx, actor, 1, 10)
			if err != nil {
				t.Fatalf("ListOwned err: %v", err)
			}
			if !rows.closed {
				t.Fatal("expected rows to be closed before commit")
			}
			if snap.Version != math.MaxInt64 || snap.Total != 6 || snap.UnreadCount != 4 || snap.Page != 1 || snap.Limit != 10 {
				t.Fatalf("unexpected snapshot metadata: %+v", snap)
			}
			if len(snap.Items) != 6 {
				t.Fatalf("len(items) = %d, want 6", len(snap.Items))
			}
			if snap.Items[0].Reference.Subject != "9223372036854775807" || snap.Items[0].Reference.ReasonCategory != "quality" || snap.Items[0].ReadAt != nil {
				t.Fatalf("unexpected moderation_rejected item: %+v", snap.Items[0])
			}
			if snap.Items[1].Reference.BatchDate != "2026-12-06" || snap.Items[1].Reference.ProblemCount != 4 || snap.Items[1].Reference.QuizCount != 2 || snap.Items[1].ReadAt == nil || !snap.Items[1].ReadAt.Equal(readTime) {
				t.Fatalf("unexpected digest item: %+v", snap.Items[1])
			}
			if snap.Items[2].Reference.ContestID != contestID || snap.Items[2].Reference.ScheduleRevision != 9 || !snap.Items[2].Reference.StartsAt.Equal(startsAt) {
				t.Fatalf("unexpected contest item: %+v", snap.Items[2])
			}
			if snap.Items[3].Kind != entity.PrecheckFailed || snap.Items[3].Reference.ReviewID != reviewID || snap.Items[3].Reference.DecisionID != uuid.Nil {
				t.Fatalf("unexpected precheck item: %+v", snap.Items[3])
			}
			if snap.Items[4].Kind != entity.ModerationApproved || snap.Items[4].Reference.ContentKind != "quiz" || snap.Items[4].Reference.Subject != quizSubject || snap.Items[4].ReadAt == nil {
				t.Fatalf("unexpected moderation_approved item: %+v", snap.Items[4])
			}
			if snap.Items[5].Kind != entity.ModerationChangesRequested || snap.Items[5].Reference.Subject != "1002" {
				t.Fatalf("unexpected moderation_changes_requested item: %+v", snap.Items[5])
			}

			if len(tx.queries) != 3 {
				t.Fatalf("expected 3 queries, got %d", len(tx.queries))
			}
			countsArgs := tx.queries[1].args
			pageArgs := tx.queries[2].args
			if !reflect.DeepEqual(countsArgs, []any{userID.String(), tc.wantIncDigest}) {
				t.Fatalf("counts args = %v, want [%s %v]", countsArgs, userID.String(), tc.wantIncDigest)
			}
			if !reflect.DeepEqual(pageArgs, []any{userID.String(), tc.wantIncDigest, 10, int64(0)}) {
				t.Fatalf("page args = %v, want [%s %v 10 0]", pageArgs, userID.String(), tc.wantIncDigest)
			}
			if !strings.Contains(tx.queries[2].sql, "ORDER BY created_at DESC, id DESC") {
				t.Fatalf("missing deterministic ORDER BY in %q", tx.queries[2].sql)
			}

			txCount := &fakeReadTx{
				queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
					if sql == queryRecipientVersionSQL {
						return stubRow{scanFn: func(dest ...any) error {
							*(dest[0].(*int64)) = math.MaxInt64
							return nil
						}}
					}
					return stubRow{scanFn: func(dest ...any) error {
						*(dest[0].(*int64)) = 4
						return nil
					}}
				},
			}
			store.beginTx = func(context.Context, pgx.TxOptions) (readTx, error) { return txCount, nil }
			countSnap, err := store.CountUnread(ctx, actor)
			if err != nil {
				t.Fatalf("CountUnread err: %v", err)
			}
			if countSnap.UnreadCount != 4 || countSnap.Version != math.MaxInt64 {
				t.Fatalf("unexpected CountUnread snapshot: %+v", countSnap)
			}
			if !reflect.DeepEqual(txCount.queries[1].args, []any{userID.String(), tc.wantIncDigest}) {
				t.Fatalf("CountUnread args = %v, want [%s %v]", txCount.queries[1].args, userID.String(), tc.wantIncDigest)
			}
		})
	}
}

func TestInboxStoreErrorAndRollbackPaths(t *testing.T) {
	actor := validTestActor(auth.User)

	t.Run("nil_store_or_nil_pool_returns_unavailable", func(t *testing.T) {
		var nilStore *InboxStore
		if _, err := nilStore.CountUnread(context.Background(), actor); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("err = %v, want ErrUnavailable", err)
		}
		emptyStore := &InboxStore{}
		if _, err := emptyStore.ListOwned(context.Background(), actor, 1, 20); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("err = %v, want ErrUnavailable", err)
		}
	})

	t.Run("canceled_context_returns_unavailable", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		store := &InboxStore{
			beginTx: func(context.Context, pgx.TxOptions) (readTx, error) {
				t.Fatal("BeginTx must not be called with canceled ctx")
				return nil, nil
			},
		}
		if _, err := store.ListOwned(ctx, actor, 1, 20); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("err = %v, want ErrUnavailable", err)
		}
	})

	t.Run("begin_tx_failure", func(t *testing.T) {
		store := &InboxStore{
			beginTx: func(context.Context, pgx.TxOptions) (readTx, error) {
				return nil, errors.New("pool exhausted")
			},
		}
		if _, err := store.CountUnread(context.Background(), actor); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("err = %v, want ErrUnavailable", err)
		}
	})

	t.Run("counts_query_failure_rolls_back", func(t *testing.T) {
		tx := &fakeReadTx{
			queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
				if sql == queryRecipientVersionSQL {
					return stubRow{scanFn: func(dest ...any) error {
						*(dest[0].(*int64)) = 1
						return nil
					}}
				}
				return stubRow{scanFn: func(...any) error { return errors.New("db timeout") }}
			},
		}
		store := &InboxStore{beginTx: func(context.Context, pgx.TxOptions) (readTx, error) { return tx, nil }}
		if _, err := store.ListOwned(context.Background(), actor, 1, 20); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("err = %v, want ErrUnavailable", err)
		}
		if !tx.rolledBack || tx.committed {
			t.Fatalf("expected rollback without commit, got rolledBack=%v committed=%v", tx.rolledBack, tx.committed)
		}
	})

	t.Run("rows_err_and_commit_failure_roll_back", func(t *testing.T) {
		txRowsErr := &fakeReadTx{
			queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
				if sql == queryRecipientVersionSQL {
					return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*int64)) = 1; return nil }}
				}
				return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*int64)) = 1; *(dest[1].(*int64)) = 1; return nil }}
			},
			queryFn: func(context.Context, string, ...any) (pgx.Rows, error) {
				return &fakeRows{rowsErr: errors.New("stream broken")}, nil
			},
		}
		store := &InboxStore{beginTx: func(context.Context, pgx.TxOptions) (readTx, error) { return txRowsErr, nil }}
		if _, err := store.ListOwned(context.Background(), actor, 1, 20); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("err = %v, want ErrUnavailable", err)
		}
		if !txRowsErr.rolledBack {
			t.Fatal("expected rollback on rows.Err()")
		}

		txCommitErr := &fakeReadTx{
			queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
				if sql == queryRecipientVersionSQL {
					return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*int64)) = 1; return nil }}
				}
				return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*int64)) = 0; return nil }}
			},
			commitErr: errors.New("serialization failure"),
		}
		store.beginTx = func(context.Context, pgx.TxOptions) (readTx, error) { return txCommitErr, nil }
		if _, err := store.CountUnread(context.Background(), actor); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("err = %v, want ErrUnavailable", err)
		}
		if !txCommitErr.rolledBack {
			t.Fatal("expected rollback on Commit error")
		}
	})
}
