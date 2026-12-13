package inbox_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/usecase/inbox"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

type stubInboxStore struct {
	listCalled  int
	countCalled int
	markCalled  int

	gotActor  auth.Actor
	gotPage   int
	gotLimit  int
	gotItemID uuid.UUID

	listFn  func(context.Context, auth.Actor, int, int) (entity.Snapshot, error)
	countFn func(context.Context, auth.Actor) (entity.Snapshot, error)
	markFn  func(context.Context, auth.Actor, uuid.UUID) (entity.ReadState, error)
}

func (s *stubInboxStore) ListOwned(ctx context.Context, actor auth.Actor, page, limit int) (entity.Snapshot, error) {
	s.listCalled++
	s.gotActor = actor
	s.gotPage = page
	s.gotLimit = limit
	if s.listFn != nil {
		return s.listFn(ctx, actor, page, limit)
	}
	return entity.Snapshot{}, nil
}

func (s *stubInboxStore) CountUnread(ctx context.Context, actor auth.Actor) (entity.Snapshot, error) {
	s.countCalled++
	s.gotActor = actor
	if s.countFn != nil {
		return s.countFn(ctx, actor)
	}
	return entity.Snapshot{}, nil
}

func (s *stubInboxStore) MarkReadOwned(ctx context.Context, actor auth.Actor, id uuid.UUID) (entity.ReadState, error) {
	s.markCalled++
	s.gotActor = actor
	s.gotItemID = id
	if s.markFn != nil {
		return s.markFn(ctx, actor, id)
	}
	return entity.ReadState{}, nil
}

func TestServiceAuthorizationAndNoPortMutationOnInvalidInput(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(200, 0).UTC()
	validID := uuid.MustParse("11111111-1111-4111-8111-111111111111")

	t.Run("rejects_untrusted_expired_revoked_and_unsupported_role_before_store", func(t *testing.T) {
		cases := []struct {
			name    string
			mutate  func(*auth.Actor, *testkit.Revocations)
			wantErr error
		}{
			{
				name:    "untrusted_ingress",
				mutate:  func(a *auth.Actor, _ *testkit.Revocations) { a.TrustedIngress = false },
				wantErr: domain.ErrUnauthenticated,
			},
			{
				name:    "nil_user_id",
				mutate:  func(a *auth.Actor, _ *testkit.Revocations) { a.UserID = uuid.Nil },
				wantErr: domain.ErrUnauthenticated,
			},
			{
				name:    "expired_session",
				mutate:  func(a *auth.Actor, _ *testkit.Revocations) { a.SessionEXP = now.Unix() },
				wantErr: domain.ErrUnauthenticated,
			},
			{
				name:    "future_iat",
				mutate:  func(a *auth.Actor, _ *testkit.Revocations) { a.SessionIAT = now.Unix() + 1 },
				wantErr: domain.ErrUnauthenticated,
			},
			{
				name:    "revoked_logout_all",
				mutate:  func(a *auth.Actor, r *testkit.Revocations) { r.Set(a.SessionIAT, false) },
				wantErr: domain.ErrUnauthenticated,
			},
			{
				name:    "unsupported_role",
				mutate:  func(a *auth.Actor, _ *testkit.Revocations) { a.Role = auth.Role("contributor") },
				wantErr: domain.ErrForbidden,
			},
			{
				name:    "revocation_unavailable",
				mutate:  func(_ *auth.Actor, r *testkit.Revocations) { r.Set(0, true) },
				wantErr: domain.ErrUnavailable,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				store := &stubInboxStore{}
				rev := new(testkit.Revocations)
				actor := testkit.Actor()
				tc.mutate(&actor, rev)
				svc := inbox.NewService(store, rev, testkit.NewClock(now))

				if _, err := svc.List(ctx, actor, 1, 20); !errors.Is(err, tc.wantErr) {
					t.Fatalf("List err = %v, want %v", err, tc.wantErr)
				}
				if _, err := svc.CountUnread(ctx, actor); !errors.Is(err, tc.wantErr) {
					t.Fatalf("CountUnread err = %v, want %v", err, tc.wantErr)
				}
				if _, err := svc.MarkRead(ctx, actor, validID, true); !errors.Is(err, tc.wantErr) {
					t.Fatalf("MarkRead err = %v, want %v", err, tc.wantErr)
				}
				if store.listCalled != 0 || store.countCalled != 0 || store.markCalled != 0 {
					t.Fatalf("store called on failed auth: list=%d count=%d mark=%d", store.listCalled, store.countCalled, store.markCalled)
				}
			})
		}
	})

	t.Run("nil_dependencies_fail_closed", func(t *testing.T) {
		actor := testkit.Actor()
		clock := testkit.NewClock(now)
		rev := new(testkit.Revocations)
		store := &stubInboxStore{}

		var nilSvc *inbox.Service
		if _, err := nilSvc.List(ctx, actor, 1, 20); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("nil service err = %v, want ErrUnavailable", err)
		}
		if _, err := inbox.NewService(nil, rev, clock).CountUnread(ctx, actor); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("nil store err = %v, want ErrUnavailable", err)
		}
		if _, err := inbox.NewService(store, rev, nil).MarkRead(ctx, actor, validID, true); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("nil clock err = %v, want ErrUnavailable", err)
		}
		if _, err := inbox.NewService(store, nil, clock).List(ctx, actor, 1, 20); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("nil revocations err = %v, want ErrUnavailable", err)
		}
		if store.listCalled != 0 || store.countCalled != 0 || store.markCalled != 0 {
			t.Fatal("store must not be called when dependencies fail closed")
		}
	})

	t.Run("invalid_pagination_and_mark_read_inputs_never_call_store", func(t *testing.T) {
		store := &stubInboxStore{}
		svc := inbox.NewService(store, new(testkit.Revocations), testkit.NewClock(now))
		actor := testkit.Actor()

		for _, tc := range []struct {
			name        string
			page, limit int
		}{
			{"page_zero", 0, 20},
			{"page_negative", -1, 20},
			{"limit_zero", 1, 0},
			{"limit_negative", 1, -5},
			{"limit_over_max", 1, inbox.MaxLimit + 1},
			{"offset_overflow", math.MaxInt64/20 + 2, 20},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := svc.List(ctx, actor, tc.page, tc.limit); !errors.Is(err, inbox.ErrInvalidPagination) {
					t.Fatalf("List err = %v, want ErrInvalidPagination", err)
				}
			})
		}

		if _, err := svc.MarkRead(ctx, actor, uuid.Nil, true); !errors.Is(err, inbox.ErrInvalidNotificationID) {
			t.Fatalf("MarkRead nil ID err = %v, want ErrInvalidNotificationID", err)
		}
		if _, err := svc.MarkRead(ctx, actor, validID, false); !errors.Is(err, inbox.ErrInvalidMarkRead) {
			t.Fatalf("MarkRead isRead=false err = %v, want ErrInvalidMarkRead", err)
		}
		if store.listCalled != 0 || store.markCalled != 0 {
			t.Fatalf("store called on invalid input: list=%d mark=%d", store.listCalled, store.markCalled)
		}
	})
}

func TestServiceOperationsAndErrorPropagation(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(200, 0).UTC()
	actor := testkit.Actor()
	itemID := uuid.MustParse("22222222-2222-4222-8222-222222222222")

	t.Run("list_empty_and_total_pages_with_max_int64", func(t *testing.T) {
		store := &stubInboxStore{
			listFn: func(context.Context, auth.Actor, int, int) (entity.Snapshot, error) {
				return entity.Snapshot{Total: 0, UnreadCount: 0, Version: 0}, nil
			},
		}
		svc := inbox.NewService(store, new(testkit.Revocations), testkit.NewClock(now))

		res, err := svc.List(ctx, actor, 1, 20)
		if err != nil {
			t.Fatalf("List err = %v", err)
		}
		if res.Items == nil || len(res.Items) != 0 || res.TotalPages != 0 || res.Page != 1 || res.Limit != 20 {
			t.Fatalf("unexpected empty result: %+v", res)
		}

		store.listFn = func(context.Context, auth.Actor, int, int) (entity.Snapshot, error) {
			return entity.Snapshot{
				Items:       []entity.Item{{ID: itemID, RecipientID: actor.UserID, Kind: entity.PrecheckFailed}},
				Total:       41,
				UnreadCount: 3,
				Version:     math.MaxInt64,
			}, nil
		}
		res, err = svc.List(ctx, actor, 2, 20)
		if err != nil {
			t.Fatalf("List non-empty err = %v", err)
		}
		if res.TotalPages != 3 || res.Version != math.MaxInt64 || res.UnreadCount != 3 || len(res.Items) != 1 {
			t.Fatalf("unexpected list result: %+v", res)
		}
	})

	t.Run("count_unread_and_mark_read_delegate_and_propagate_errors", func(t *testing.T) {
		readAt := time.Date(2026, 12, 6, 2, 1, 0, 0, time.UTC)
		store := &stubInboxStore{
			countFn: func(context.Context, auth.Actor) (entity.Snapshot, error) {
				return entity.Snapshot{UnreadCount: 5, Version: 9}, nil
			},
			markFn: func(context.Context, auth.Actor, uuid.UUID) (entity.ReadState, error) {
				return entity.ReadState{ID: itemID, ReadAt: readAt, UnreadCount: 4, Version: 10}, nil
			},
		}
		svc := inbox.NewService(store, new(testkit.Revocations), testkit.NewClock(now))

		cnt, err := svc.CountUnread(ctx, actor)
		if err != nil || cnt.UnreadCount != 5 || cnt.Version != 9 {
			t.Fatalf("CountUnread got (%+v, %v)", cnt, err)
		}

		st, err := svc.MarkRead(ctx, actor, itemID, true)
		if err != nil || st.ID != itemID || !st.ReadAt.Equal(readAt) || st.UnreadCount != 4 || st.Version != 10 {
			t.Fatalf("MarkRead got (%+v, %v)", st, err)
		}

		store.markFn = func(context.Context, auth.Actor, uuid.UUID) (entity.ReadState, error) {
			return entity.ReadState{}, domain.ErrNotFound
		}
		if _, err := svc.MarkRead(ctx, actor, itemID, true); !errors.Is(err, domain.ErrNotFound) {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}

		unexpected := errors.New("unexpected internal")
		store.countFn = func(context.Context, auth.Actor) (entity.Snapshot, error) {
			return entity.Snapshot{}, unexpected
		}
		if _, err := svc.CountUnread(ctx, actor); !errors.Is(err, unexpected) {
			t.Fatalf("expected unexpected error, got %v", err)
		}

		store.listFn = func(context.Context, auth.Actor, int, int) (entity.Snapshot, error) {
			return entity.Snapshot{}, domain.ErrUnavailable
		}
		if _, err := svc.List(ctx, actor, 1, 20); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("expected List ErrUnavailable, got %v", err)
		}

		store.markFn = func(context.Context, auth.Actor, uuid.UUID) (entity.ReadState, error) {
			return entity.ReadState{}, domain.ErrUnavailable
		}
		if _, err := svc.MarkRead(ctx, actor, itemID, true); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("expected MarkRead ErrUnavailable, got %v", err)
		}
	})

	t.Run("rejects_corrupted_store_snapshots_and_visibility_mismatches", func(t *testing.T) {
		foreignActor := actor
		foreignActor.UserID = uuid.MustParse("99999999-9999-4999-8999-999999999999")
		svc := inbox.NewService(&stubInboxStore{
			listFn: func(context.Context, auth.Actor, int, int) (entity.Snapshot, error) {
				return entity.Snapshot{
					Items:   []entity.Item{{ID: itemID, RecipientID: foreignActor.UserID, Kind: entity.PrecheckFailed}},
					Total:   1,
					Version: 1,
				}, nil
			},
			countFn: func(context.Context, auth.Actor) (entity.Snapshot, error) {
				return entity.Snapshot{UnreadCount: -1, Version: 1}, nil
			},
			markFn: func(context.Context, auth.Actor, uuid.UUID) (entity.ReadState, error) {
				return entity.ReadState{ID: uuid.New(), ReadAt: now, Version: 1}, nil
			},
		}, new(testkit.Revocations), testkit.NewClock(now))

		if _, err := svc.List(ctx, actor, 1, 20); err == nil {
			t.Fatal("expected visibility mismatch error from List")
		}
		if _, err := svc.CountUnread(ctx, actor); err == nil {
			t.Fatal("expected negative unread count error from CountUnread")
		}
		if _, err := svc.MarkRead(ctx, actor, itemID, true); err == nil {
			t.Fatal("expected mismatched ID error from MarkRead")
		}
	})
}
