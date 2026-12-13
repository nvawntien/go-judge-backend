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

func TestServiceMarkReadIdempotencyRetryAndValidation(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(200, 0).UTC()
	firstReadAt := time.Date(2026, 12, 8, 1, 0, 0, 0, time.UTC)
	itemID := uuid.MustParse("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa")

	t.Run("retains_first_read_at_across_retry_after_intervening_mutation", func(t *testing.T) {
		calls := 0
		store := &stubInboxStore{
			markFn: func(context.Context, auth.Actor, uuid.UUID) (entity.ReadState, error) {
				calls++
				if calls == 1 {
					return entity.ReadState{ID: itemID, ReadAt: firstReadAt, UnreadCount: 1, Version: 2}, nil
				}
				return entity.ReadState{ID: itemID, ReadAt: firstReadAt, UnreadCount: 3, Version: 5}, nil
			},
		}
		svc := inbox.NewService(store, new(testkit.Revocations), testkit.NewClock(now))
		actor := testkit.Actor()

		st1, err := svc.MarkRead(ctx, actor, itemID, true)
		if err != nil {
			t.Fatalf("first MarkRead err = %v", err)
		}
		st2, err := svc.MarkRead(ctx, actor, itemID, true)
		if err != nil {
			t.Fatalf("retry MarkRead err = %v", err)
		}
		if !st2.ReadAt.Equal(st1.ReadAt) || st2.Version != 5 || st2.UnreadCount != 3 {
			t.Fatalf("unexpected retry ReadState: %+v", st2)
		}
	})

	t.Run("recovers_after_unavailable_uncertain_commit_and_supports_max_int64_version", func(t *testing.T) {
		attempt := 0
		store := &stubInboxStore{
			markFn: func(context.Context, auth.Actor, uuid.UUID) (entity.ReadState, error) {
				attempt++
				if attempt == 1 {
					return entity.ReadState{}, domain.ErrUnavailable
				}
				return entity.ReadState{ID: itemID, ReadAt: firstReadAt, UnreadCount: 0, Version: math.MaxInt64}, nil
			},
		}
		svc := inbox.NewService(store, new(testkit.Revocations), testkit.NewClock(now))
		actor := testkit.Actor()

		if _, err := svc.MarkRead(ctx, actor, itemID, true); !errors.Is(err, domain.ErrUnavailable) {
			t.Fatalf("first attempt err = %v, want domain.ErrUnavailable", err)
		}
		st, err := svc.MarkRead(ctx, actor, itemID, true)
		if err != nil {
			t.Fatalf("retry err = %v", err)
		}
		if st.Version != math.MaxInt64 || !st.ReadAt.Equal(firstReadAt) || st.UnreadCount != 0 {
			t.Fatalf("unexpected recovered ReadState: %+v", st)
		}
	})

	t.Run("rejects_corrupted_read_state_fields", func(t *testing.T) {
		actor := testkit.Actor()
		cases := []struct {
			name  string
			state entity.ReadState
		}{
			{"zero_read_at", entity.ReadState{ID: itemID, UnreadCount: 0, Version: 1}},
			{"negative_unread", entity.ReadState{ID: itemID, ReadAt: firstReadAt, UnreadCount: -1, Version: 1}},
			{"negative_version", entity.ReadState{ID: itemID, ReadAt: firstReadAt, UnreadCount: 0, Version: -1}},
			{"mismatched_id", entity.ReadState{ID: uuid.New(), ReadAt: firstReadAt, UnreadCount: 0, Version: 1}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				store := &stubInboxStore{
					markFn: func(context.Context, auth.Actor, uuid.UUID) (entity.ReadState, error) {
						return tc.state, nil
					},
				}
				svc := inbox.NewService(store, new(testkit.Revocations), testkit.NewClock(now))
				if _, err := svc.MarkRead(ctx, actor, itemID, true); err == nil {
					t.Fatalf("expected error for corrupted ReadState %+v", tc.state)
				}
			})
		}
	})

	t.Run("expired_actor_after_clock_advance_never_mutates_store", func(t *testing.T) {
		store := &stubInboxStore{}
		clock := testkit.NewClock(now)
		svc := inbox.NewService(store, new(testkit.Revocations), clock)
		actor := testkit.Actor() // SessionEXP = 1000
		clock.Advance(900 * time.Second)

		if _, err := svc.MarkRead(ctx, actor, itemID, true); !errors.Is(err, domain.ErrUnauthenticated) {
			t.Fatalf("expired actor err = %v, want domain.ErrUnauthenticated", err)
		}
		if store.markCalled != 0 {
			t.Fatalf("store.MarkReadOwned called %d times for expired actor, want 0", store.markCalled)
		}
	})
}
