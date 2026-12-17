package realtime_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"

	"go-judge-system/services/notification/internal/application/usecase/realtime"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

type snapshotReaderFunc func(context.Context, auth.Actor) (entity.Snapshot, error)

func (f snapshotReaderFunc) Snapshot(ctx context.Context, actor auth.Actor) (entity.Snapshot, error) {
	return f(ctx, actor)
}

func TestSnapshotKeepsCountsPerActorAndVersionExact(t *testing.T) {
	mod := testkit.Actor()
	mod.Role = auth.Moderator
	user := mod
	user.Role = auth.User
	foreign := user
	foreign.UserID = uuid.UUID{2}
	clock := testkit.NewClock(time.Unix(200, 0))
	service := realtime.NewSnapshotService(snapshotReaderFunc(func(_ context.Context, a auth.Actor) (entity.Snapshot, error) {
		if a.UserID == foreign.UserID {
			return entity.Snapshot{}, nil
		}
		count := int64(2)
		if a.Visible(a.UserID, string(entity.ModeratorDigest)) {
			count = 5
		}
		return entity.Snapshot{Version: math.MaxInt64, UnreadCount: count}, nil
	}), clock, new(testkit.Revocations))

	for _, tc := range []struct {
		actor auth.Actor
		want  string
	}{
		{mod, `{"version":"9223372036854775807","unread_count":5}`},
		{user, `{"version":"9223372036854775807","unread_count":2}`},
		{foreign, `{"version":"0","unread_count":0}`},
		{user, `{"version":"9223372036854775807","unread_count":2}`},
		{mod, `{"version":"9223372036854775807","unread_count":5}`},
	} {
		state, err := service.Read(t.Context(), tc.actor)
		if err != nil {
			t.Fatal(err)
		}
		value, err := json.Marshal(state)
		if err != nil || string(value) != tc.want {
			t.Fatalf("snapshot = %s, want %s: %v", value, tc.want, err)
		}
	}
}

func TestSnapshotRechecksSessionAfterReading(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*testkit.Clock, *testkit.Revocations)
		err    error
		read   bool
	}{
		{"unavailable before reading", func(_ *testkit.Clock, r *testkit.Revocations) { r.Set(0, true) }, domain.ErrUnavailable, false},
		{"revoked during read", func(_ *testkit.Clock, r *testkit.Revocations) { r.Set(150, false) }, domain.ErrUnauthenticated, true},
		{"unavailable during read", func(_ *testkit.Clock, r *testkit.Revocations) { r.Set(0, true) }, domain.ErrUnavailable, true},
		{"original expiry during read", func(c *testkit.Clock, _ *testkit.Revocations) { c.Advance(800 * time.Second) }, domain.ErrUnauthenticated, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clock := testkit.NewClock(time.Unix(200, 0))
			revocations := new(testkit.Revocations)
			if !tc.read {
				tc.change(clock, revocations)
			}
			called := false
			service := realtime.NewSnapshotService(snapshotReaderFunc(func(context.Context, auth.Actor) (entity.Snapshot, error) {
				called = true
				tc.change(clock, revocations)
				return entity.Snapshot{Version: 8, UnreadCount: 3}, nil
			}), clock, revocations)
			got, err := service.Read(t.Context(), testkit.Actor())
			if !errors.Is(err, tc.err) || got != (realtime.Snapshot{}) || called != tc.read {
				t.Fatalf("snapshot released after invalid authority: %+v, %v, read=%t", got, err, called)
			}
		})
	}
}

func TestSnapshotStopsOnDBFailureAndCancellation(t *testing.T) {
	for _, shouldCancel := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		service := realtime.NewSnapshotService(snapshotReaderFunc(func(context.Context, auth.Actor) (entity.Snapshot, error) {
			if shouldCancel {
				cancel()
				return entity.Snapshot{Version: 8, UnreadCount: 3}, nil
			}
			return entity.Snapshot{}, domain.ErrUnavailable
		}), testkit.NewClock(time.Unix(200, 0)), new(testkit.Revocations))
		snapshot, err := service.Read(ctx, testkit.Actor())
		cancel()
		want := domain.ErrUnavailable
		if shouldCancel {
			want = context.Canceled
		}
		if !errors.Is(err, want) || snapshot != (realtime.Snapshot{}) {
			t.Fatalf("snapshot = %+v, error = %v", snapshot, err)
		}
	}
}
