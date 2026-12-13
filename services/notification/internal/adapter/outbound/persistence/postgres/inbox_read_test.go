package postgres

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
)

func TestMarkReadOwnedValidationBeforeSQL(t *testing.T) {
	ctx := context.Background()
	itemID := uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")
	store := &InboxStore{
		beginTx: func(context.Context, pgx.TxOptions) (readTx, error) {
			t.Fatal("BeginTx must not be called on invalid actor or notification ID")
			return nil, nil
		},
	}

	t.Run("rejects_unauthenticated_actor", func(t *testing.T) {
		for _, actor := range []auth.Actor{
			{},
			{UserID: uuid.New(), Role: auth.User, TrustedIngress: false},
			{UserID: uuid.Nil, Role: auth.User, TrustedIngress: true},
		} {
			if _, err := store.MarkReadOwned(ctx, actor, itemID); !errors.Is(err, domain.ErrUnauthenticated) {
				t.Fatalf("MarkReadOwned err = %v, want domain.ErrUnauthenticated", err)
			}
		}
	})

	t.Run("rejects_unsupported_role", func(t *testing.T) {
		actor := validTestActor(auth.Role("contributor"))
		if _, err := store.MarkReadOwned(ctx, actor, itemID); !errors.Is(err, domain.ErrForbidden) {
			t.Fatalf("MarkReadOwned err = %v, want domain.ErrForbidden", err)
		}
	})

	t.Run("rejects_nil_notification_id", func(t *testing.T) {
		actor := validTestActor(auth.User)
		if _, err := store.MarkReadOwned(ctx, actor, uuid.Nil); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("MarkReadOwned err = %v, want domain.ErrNotFound", err)
		}
	})

	t.Run("nil_store_pool_ctx_or_canceled_ctx_returns_unavailable", func(t *testing.T) {
		actor := validTestActor(auth.User)
		var nilStore *InboxStore
		if _, err := nilStore.MarkReadOwned(ctx, actor, itemID); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("nil store err = %v, want domain.ErrUnavailable", err)
		}
		if _, err := (&InboxStore{}).MarkReadOwned(ctx, actor, itemID); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("empty store err = %v, want domain.ErrUnavailable", err)
		}
		if _, err := store.MarkReadOwned(nil, actor, itemID); !errors.Is(err, domain.ErrUnavailable) { //nolint:staticcheck // testing defensive nil context check
			t.Fatalf("nil ctx err = %v, want domain.ErrUnavailable", err)
		}
		canceledCtx, cancel := context.WithCancel(ctx)
		cancel()
		if _, err := store.MarkReadOwned(canceledCtx, actor, itemID); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("canceled ctx err = %v, want domain.ErrUnavailable", err)
		}
	})

	t.Run("begin_tx_error_or_nil_tx_returns_unavailable", func(t *testing.T) {
		actor := validTestActor(auth.User)
		errStore := &InboxStore{
			beginTx: func(context.Context, pgx.TxOptions) (readTx, error) {
				return nil, errors.New("pool exhausted")
			},
		}
		if _, err := errStore.MarkReadOwned(ctx, actor, itemID); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("beginTx err = %v, want domain.ErrUnavailable", err)
		}

		nilTxStore := &InboxStore{
			beginTx: func(context.Context, pgx.TxOptions) (readTx, error) {
				return nil, nil
			},
		}
		if _, err := nilTxStore.MarkReadOwned(ctx, actor, itemID); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("nil tx err = %v, want domain.ErrUnavailable", err)
		}
	})
}

func TestMarkReadOwnedLockOrderAndFirstTransition(t *testing.T) {
	ctx := context.Background()
	itemID := uuid.MustParse("22222222-2222-4222-8222-222222222222")
	loc := time.FixedZone("UTC+7", 7*3600)
	localReadAt := time.Date(2026, 12, 8, 8, 30, 0, 123456000, loc)
	wantUTC := localReadAt.UTC()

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
			var gotOpts pgx.TxOptions
			tx := &fakeReadTx{
				queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
					switch sql {
					case queryLockRecipientStateSQL:
						return stubRow{scanFn: func(dest ...any) error {
							*(dest[0].(*int64)) = 4
							return nil
						}}
					case queryLockOwnedVisibleItemSQL:
						return stubRow{scanFn: func(dest ...any) error {
							*(dest[0].(*pgtype.Timestamptz)) = pgtype.Timestamptz{}
							return nil
						}}
					case updateInboxItemReadAtSQL:
						return stubRow{scanFn: func(dest ...any) error {
							*(dest[0].(*pgtype.Timestamptz)) = pgtype.Timestamptz{Time: localReadAt, Valid: true}
							return nil
						}}
					case bumpRecipientVersionSQL:
						return stubRow{scanFn: func(dest ...any) error {
							*(dest[0].(*int64)) = 5
							return nil
						}}
					case queryInboxUnreadCountSQL:
						return stubRow{scanFn: func(dest ...any) error {
							*(dest[0].(*int64)) = 3
							return nil
						}}
					default:
						return stubRow{scanFn: func(...any) error { return errors.New("unexpected query") }}
					}
				},
			}
			store := &InboxStore{
				beginTx: func(_ context.Context, opts pgx.TxOptions) (readTx, error) {
					gotOpts = opts
					return tx, nil
				},
			}

			state, err := store.MarkReadOwned(ctx, actor, itemID)
			if err != nil {
				t.Fatalf("MarkReadOwned err = %v", err)
			}
			if gotOpts.IsoLevel != pgx.ReadCommitted || gotOpts.AccessMode != pgx.ReadWrite {
				t.Fatalf("TxOptions = %+v, want READ COMMITTED + READ WRITE", gotOpts)
			}
			if !tx.committed {
				t.Fatal("expected committed transaction")
			}
			if state.ID != itemID || !state.ReadAt.Equal(wantUTC) || state.ReadAt.Location() != time.UTC || state.Version != 5 || state.UnreadCount != 3 {
				t.Fatalf("unexpected ReadState: %+v", state)
			}

			wantOrder := []string{
				queryLockRecipientStateSQL,
				queryLockOwnedVisibleItemSQL,
				updateInboxItemReadAtSQL,
				bumpRecipientVersionSQL,
				queryInboxUnreadCountSQL,
			}
			if len(tx.queries) != len(wantOrder) {
				t.Fatalf("query count = %d, want %d", len(tx.queries), len(wantOrder))
			}
			for i, wantSQL := range wantOrder {
				if tx.queries[i].sql != wantSQL {
					t.Fatalf("query[%d] SQL mismatch:\n got: %q\nwant: %q", i, tx.queries[i].sql, wantSQL)
				}
			}
			if !reflect.DeepEqual(tx.queries[0].args, []any{actor.UserID.String()}) {
				t.Fatalf("recipient lock args = %v", tx.queries[0].args)
			}
			if !reflect.DeepEqual(tx.queries[1].args, []any{itemID.String(), actor.UserID.String(), tc.wantIncDigest}) {
				t.Fatalf("item lock args = %v", tx.queries[1].args)
			}
			if !reflect.DeepEqual(tx.queries[2].args, []any{itemID.String(), actor.UserID.String(), tc.wantIncDigest}) {
				t.Fatalf("item update args = %v", tx.queries[2].args)
			}
			if !reflect.DeepEqual(tx.queries[3].args, []any{actor.UserID.String()}) {
				t.Fatalf("bump version args = %v", tx.queries[3].args)
			}
			if !reflect.DeepEqual(tx.queries[4].args, []any{actor.UserID.String(), tc.wantIncDigest}) {
				t.Fatalf("unread count args = %v", tx.queries[4].args)
			}
		})
	}
}

func TestMarkReadOwnedMultiRecipientLockOrdering(t *testing.T) {
	ctx := context.Background()
	idHigh := uuid.MustParse("ffffffff-ffff-4fff-8fff-ffffffffffff")
	idMid := uuid.MustParse("55555555-5555-4555-8555-555555555555")
	idLow := uuid.MustParse("00000000-0000-4000-8000-000000000001")

	var locked []string
	q := stubRowQuerier{
		queryRowFn: func(_ context.Context, sql string, args ...any) pgx.Row {
			if sql != queryLockRecipientStateSQL {
				t.Fatalf("unexpected SQL: %q", sql)
			}
			locked = append(locked, args[0].(string))
			return stubRow{scanFn: func(dest ...any) error {
				*(dest[0].(*int64)) = int64(len(locked))
				return nil
			}}
		},
	}

	versions, err := lockRecipientStates(ctx, q, idHigh, idLow, idMid, idLow)
	if err != nil {
		t.Fatalf("lockRecipientStates err = %v", err)
	}
	wantOrder := []string{idLow.String(), idMid.String(), idHigh.String()}
	if !reflect.DeepEqual(locked, wantOrder) {
		t.Fatalf("lock order = %v, want ascending UUID order %v", locked, wantOrder)
	}
	if versions[idLow] != 1 || versions[idMid] != 2 || versions[idHigh] != 3 {
		t.Fatalf("unexpected locked versions: %v", versions)
	}

	if _, err := lockRecipientStates(ctx, nil, idLow); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("nil querier err = %v, want domain.ErrUnavailable", err)
	}
	if _, err := lockRecipientStates(ctx, q, idLow, uuid.Nil); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("nil uuid err = %v, want domain.ErrUnavailable", err)
	}
}

func TestMarkReadOwnedIdempotentRetryAndInterveningMutation(t *testing.T) {
	ctx := context.Background()
	actor := validTestActor(auth.User)
	itemID := uuid.MustParse("33333333-3333-4333-8333-333333333333")
	firstReadAt := time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC)

	currentVersion := int64(1)
	currentUnread := int64(2)
	var persistedReadAt *time.Time

	newStore := func(lastTx **fakeReadTx) *InboxStore {
		return &InboxStore{
			beginTx: func(_ context.Context, opts pgx.TxOptions) (readTx, error) {
				if opts.IsoLevel != pgx.ReadCommitted || opts.AccessMode != pgx.ReadWrite {
					t.Fatalf("unexpected tx opts: %+v", opts)
				}
				tx := &fakeReadTx{
					queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
						switch sql {
						case queryLockRecipientStateSQL:
							return stubRow{scanFn: func(dest ...any) error {
								*(dest[0].(*int64)) = currentVersion
								return nil
							}}
						case queryLockOwnedVisibleItemSQL:
							return stubRow{scanFn: func(dest ...any) error {
								if persistedReadAt == nil {
									*(dest[0].(*pgtype.Timestamptz)) = pgtype.Timestamptz{}
								} else {
									*(dest[0].(*pgtype.Timestamptz)) = pgtype.Timestamptz{Time: *persistedReadAt, Valid: true}
								}
								return nil
							}}
						case updateInboxItemReadAtSQL:
							return stubRow{scanFn: func(dest ...any) error {
								tCopy := firstReadAt
								persistedReadAt = &tCopy
								currentUnread--
								*(dest[0].(*pgtype.Timestamptz)) = pgtype.Timestamptz{Time: firstReadAt, Valid: true}
								return nil
							}}
						case bumpRecipientVersionSQL:
							return stubRow{scanFn: func(dest ...any) error {
								currentVersion++
								*(dest[0].(*int64)) = currentVersion
								return nil
							}}
						case queryInboxUnreadCountSQL:
							return stubRow{scanFn: func(dest ...any) error {
								*(dest[0].(*int64)) = currentUnread
								return nil
							}}
						default:
							return stubRow{scanFn: func(...any) error { return errors.New("unexpected query") }}
						}
					},
				}
				*lastTx = tx
				return tx, nil
			},
		}
	}

	var tx1, tx2, tx3 *fakeReadTx

	// 1. First transition: sets read_at and bumps version 1 -> 2.
	st1, err := newStore(&tx1).MarkReadOwned(ctx, actor, itemID)
	if err != nil {
		t.Fatalf("first MarkReadOwned err = %v", err)
	}
	if !st1.ReadAt.Equal(firstReadAt) || st1.Version != 2 || st1.UnreadCount != 1 {
		t.Fatalf("unexpected first ReadState: %+v", st1)
	}

	// 2. Immediate retry: keeps firstReadAt, does NOT update inbox_items or bump version.
	st2, err := newStore(&tx2).MarkReadOwned(ctx, actor, itemID)
	if err != nil {
		t.Fatalf("retry MarkReadOwned err = %v", err)
	}
	if !st2.ReadAt.Equal(firstReadAt) || st2.Version != 2 || st2.UnreadCount != 1 {
		t.Fatalf("unexpected retry ReadState: %+v", st2)
	}
	if len(tx2.queries) != 3 {
		t.Fatalf("expected 3 queries on idempotent retry (lock recipient, lock item, unread count), got %d", len(tx2.queries))
	}

	// 3. Intervening mutation advances version and unread count; retry returns latest coherent state without bumping version.
	currentVersion = math.MaxInt64
	currentUnread = 4
	st3, err := newStore(&tx3).MarkReadOwned(ctx, actor, itemID)
	if err != nil {
		t.Fatalf("post-mutation retry MarkReadOwned err = %v", err)
	}
	if !st3.ReadAt.Equal(firstReadAt) || st3.Version != math.MaxInt64 || st3.UnreadCount != 4 {
		t.Fatalf("unexpected post-mutation ReadState: %+v", st3)
	}
	if len(tx3.queries) != 3 {
		t.Fatalf("expected 3 queries on post-mutation retry, got %d", len(tx3.queries))
	}
}

func TestMarkReadOwnedOwnershipAndVisibility(t *testing.T) {
	ctx := context.Background()
	itemID := uuid.MustParse("44444444-4444-4444-8444-444444444444")

	t.Run("missing_recipient_state_returns_not_found_without_mutation", func(t *testing.T) {
		actor := validTestActor(auth.User)
		tx := &fakeReadTx{
			queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
				if sql != queryLockRecipientStateSQL {
					t.Fatalf("unexpected query after missing recipient_state: %q", sql)
				}
				return stubRow{scanFn: func(...any) error { return pgx.ErrNoRows }}
			},
		}
		store := &InboxStore{beginTx: func(context.Context, pgx.TxOptions) (readTx, error) { return tx, nil }}
		if _, err := store.MarkReadOwned(ctx, actor, itemID); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("err = %v, want domain.ErrNotFound", err)
		}
		if !tx.rolledBack || tx.committed || len(tx.queries) != 1 {
			t.Fatalf("expected rollback after single lock query, rolledBack=%v committed=%v queries=%d", tx.rolledBack, tx.committed, len(tx.queries))
		}
	})

	t.Run("hidden_digest_or_foreign_item_even_for_staff_returns_not_found", func(t *testing.T) {
		for _, tc := range []struct {
			name          string
			role          auth.Role
			wantIncDigest bool
		}{
			{"user_hidden_digest", auth.User, false},
			{"moderator_foreign_item", auth.Moderator, true},
			{"admin_foreign_item", auth.Admin, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				actor := validTestActor(tc.role)
				tx := &fakeReadTx{
					queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
						if sql == queryLockRecipientStateSQL {
							return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*int64)) = 7; return nil }}
						}
						if sql == queryLockOwnedVisibleItemSQL {
							return stubRow{scanFn: func(...any) error { return pgx.ErrNoRows }}
						}
						t.Fatalf("unexpected mutation query %q", sql)
						return nil
					},
				}
				store := &InboxStore{beginTx: func(context.Context, pgx.TxOptions) (readTx, error) { return tx, nil }}
				if _, err := store.MarkReadOwned(ctx, actor, itemID); !errors.Is(err, domain.ErrNotFound) {
					t.Fatalf("err = %v, want domain.ErrNotFound", err)
				}
				if !tx.rolledBack || tx.committed || len(tx.queries) != 2 {
					t.Fatalf("expected rollback after 2 queries, got rolledBack=%v committed=%v queries=%d", tx.rolledBack, tx.committed, len(tx.queries))
				}
				if !reflect.DeepEqual(tx.queries[1].args, []any{itemID.String(), actor.UserID.String(), tc.wantIncDigest}) {
					t.Fatalf("unexpected visibility query args: %v", tx.queries[1].args)
				}
			})
		}
	})
}

func TestMarkReadOwnedRollbackAndUncertainCommit(t *testing.T) {
	ctx := context.Background()
	actor := validTestActor(auth.User)
	itemID := uuid.MustParse("55555555-5555-4555-8555-555555555555")
	ts := time.Date(2026, 12, 8, 2, 0, 0, 0, time.UTC)

	failAtSQL := []string{
		queryLockRecipientStateSQL,
		queryLockOwnedVisibleItemSQL,
		updateInboxItemReadAtSQL,
		bumpRecipientVersionSQL,
		queryInboxUnreadCountSQL,
	}
	for _, targetSQL := range failAtSQL {
		t.Run("failure_at_"+targetSQL[:16], func(t *testing.T) {
			tx := &fakeReadTx{
				queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
					if sql == targetSQL {
						return stubRow{scanFn: func(...any) error { return errors.New("db error") }}
					}
					switch sql {
					case queryLockRecipientStateSQL:
						return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*int64)) = 1; return nil }}
					case queryLockOwnedVisibleItemSQL:
						return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*pgtype.Timestamptz)) = pgtype.Timestamptz{}; return nil }}
					case updateInboxItemReadAtSQL:
						return stubRow{scanFn: func(dest ...any) error {
							*(dest[0].(*pgtype.Timestamptz)) = pgtype.Timestamptz{Time: ts, Valid: true}
							return nil
						}}
					case bumpRecipientVersionSQL:
						return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*int64)) = 2; return nil }}
					default:
						return stubRow{scanFn: func(...any) error { return errors.New("unexpected") }}
					}
				},
			}
			store := &InboxStore{beginTx: func(context.Context, pgx.TxOptions) (readTx, error) { return tx, nil }}
			if _, err := store.MarkReadOwned(ctx, actor, itemID); !errors.Is(err, domain.ErrUnavailable) {
				t.Fatalf("err = %v, want domain.ErrUnavailable", err)
			}
			if !tx.rolledBack || tx.committed {
				t.Fatalf("expected rollback without commit, got rolledBack=%v committed=%v", tx.rolledBack, tx.committed)
			}
		})
	}

	t.Run("negative_metrics_or_zero_read_at_rolls_back", func(t *testing.T) {
		tx := &fakeReadTx{
			queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
				switch sql {
				case queryLockRecipientStateSQL:
					return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*int64)) = 1; return nil }}
				case queryLockOwnedVisibleItemSQL:
					return stubRow{scanFn: func(dest ...any) error {
						*(dest[0].(*pgtype.Timestamptz)) = pgtype.Timestamptz{Time: time.Time{}, Valid: true}
						return nil
					}}
				default:
					return stubRow{scanFn: func(...any) error { return errors.New("unexpected") }}
				}
			},
		}
		store := &InboxStore{beginTx: func(context.Context, pgx.TxOptions) (readTx, error) { return tx, nil }}
		if _, err := store.MarkReadOwned(ctx, actor, itemID); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("zero existing read_at err = %v, want ErrUnavailable", err)
		}
		if !tx.rolledBack || tx.committed {
			t.Fatal("expected rollback on zero existing read_at")
		}
	})

	t.Run("uncertain_commit_maps_to_unavailable_and_recovers_on_retry", func(t *testing.T) {
		// Simulate server committing durably while client receives an uncertain connection error on Commit().
		committedOnServer := false
		tx1 := &fakeReadTx{
			queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
				switch sql {
				case queryLockRecipientStateSQL:
					return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*int64)) = 1; return nil }}
				case queryLockOwnedVisibleItemSQL:
					return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*pgtype.Timestamptz)) = pgtype.Timestamptz{}; return nil }}
				case updateInboxItemReadAtSQL:
					return stubRow{scanFn: func(dest ...any) error {
						*(dest[0].(*pgtype.Timestamptz)) = pgtype.Timestamptz{Time: ts, Valid: true}
						return nil
					}}
				case bumpRecipientVersionSQL:
					return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*int64)) = 2; return nil }}
				case queryInboxUnreadCountSQL:
					return stubRow{scanFn: func(dest ...any) error {
						committedOnServer = true
						*(dest[0].(*int64)) = 0
						return nil
					}}
				default:
					return stubRow{scanFn: func(...any) error { return errors.New("unexpected") }}
				}
			},
			commitErr: errors.New("unexpected EOF during commit"),
		}
		tx2 := &fakeReadTx{
			queryRowFn: func(_ context.Context, sql string, _ ...any) pgx.Row {
				switch sql {
				case queryLockRecipientStateSQL:
					return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*int64)) = 2; return nil }}
				case queryLockOwnedVisibleItemSQL:
					return stubRow{scanFn: func(dest ...any) error {
						*(dest[0].(*pgtype.Timestamptz)) = pgtype.Timestamptz{Time: ts, Valid: true}
						return nil
					}}
				case queryInboxUnreadCountSQL:
					return stubRow{scanFn: func(dest ...any) error { *(dest[0].(*int64)) = 0; return nil }}
				default:
					return stubRow{scanFn: func(...any) error { return errors.New("unexpected mutation on retry") }}
				}
			},
		}

		attempt := 0
		store := &InboxStore{
			beginTx: func(context.Context, pgx.TxOptions) (readTx, error) {
				attempt++
				if attempt == 1 {
					return tx1, nil
				}
				return tx2, nil
			},
		}

		if _, err := store.MarkReadOwned(ctx, actor, itemID); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("uncertain commit err = %v, want domain.ErrUnavailable", err)
		}
		if !committedOnServer || !tx1.rolledBack {
			t.Fatalf("expected uncertain commit attempt + rollback cleanup: server=%v rolledBack=%v", committedOnServer, tx1.rolledBack)
		}

		recovered, err := store.MarkReadOwned(ctx, actor, itemID)
		if err != nil {
			t.Fatalf("retry after uncertain commit err = %v", err)
		}
		if !recovered.ReadAt.Equal(ts) || recovered.Version != 2 || recovered.UnreadCount != 0 {
			t.Fatalf("unexpected recovered ReadState: %+v", recovered)
		}
		if len(tx2.queries) != 3 {
			t.Fatalf("retry must not re-mutate: queries=%d", len(tx2.queries))
		}
	})
}
