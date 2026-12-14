package runtime

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestRatingTickTraversesUnavailablePrefixAndRetriesNextSweep(t *testing.T) {
	ctx := context.Background()
	rows := make([]application.RatingCursor, 25)
	finalized := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	for i := range rows {
		rows[i] = application.RatingCursor{FinalizedAt: finalized, ContestID: fmt.Sprintf("a0000000-0000-4000-8000-%012d", i+1)}
	}
	var cursor application.RatingCursor
	applied := map[string]bool{}
	restored := false
	queried := []int{}
	due := func(ctx context.Context, after application.RatingCursor, limit int) ([]application.RatingCursor, error) {
		if limit != 20 {
			t.Fatalf("unbounded query limit%d", limit)
		}
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 2*time.Second {
			t.Fatal("unbounded query")
		}
		batch := []application.RatingCursor{}
		for _, row := range rows {
			if applied[row.ContestID] || (!after.FinalizedAt.IsZero() && (row.FinalizedAt.Before(after.FinalizedAt) || row.FinalizedAt.Equal(after.FinalizedAt) && row.ContestID <= after.ContestID)) {
				continue
			}
			batch = append(batch, row)
			if len(batch) == limit {
				break
			}
		}
		queried = append(queried, len(batch))
		return batch, nil
	}
	apply := func(ctx context.Context, id string) (domain.RatingApplication, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 30*time.Second {
			t.Fatal("unbounded application step")
		}
		if !restored && id <= rows[19].ContestID {
			return domain.RatingApplication{}, application.ErrUnavailable
		}
		applied[id] = true
		return domain.RatingApplication{}, nil
	}
	ratingTick(ctx, &cursor, due, apply, zap.NewNop())
	if cursor != rows[19] || len(applied) != 0 {
		t.Fatalf("prefix cursor%+v applications%d", cursor, len(applied))
	}
	ratingTick(ctx, &cursor, due, apply, zap.NewNop())
	if cursor != rows[24] || len(applied) != 5 {
		t.Fatalf("later eligible contests starved: cursor%+v applications%d", cursor, len(applied))
	}
	ratingTick(ctx, &cursor, due, apply, zap.NewNop())
	if cursor != (application.RatingCursor{}) {
		t.Fatal("end did not reset cursor")
	}
	restored = true
	ratingTick(ctx, &cursor, due, apply, zap.NewNop())
	if len(applied) != 25 {
		t.Fatalf("restored prefix not retried %d", len(applied))
	}
	ratingTick(ctx, &cursor, due, apply, zap.NewNop())
	if cursor != (application.RatingCursor{}) || !reflect.DeepEqual(queried, []int{20, 5, 0, 20, 0}) {
		t.Fatalf("wrap/empty behavior %+v %v", cursor, queried)
	}
}

func TestRatingTickQueryFailureCancellationAndSafeDiagnostics(t *testing.T) {
	initial := application.RatingCursor{FinalizedAt: time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC), ContestID: "a0000000-0000-4000-8000-000000000001"}
	cursor := initial
	core, observed := observer.New(zapcore.InfoLevel)
	log := zap.New(core)
	sentinel := errors.New("PRIVATE_ACCOUNT_EVIDENCE_SENSITIVE")
	ratingTick(context.Background(), &cursor, func(context.Context, application.RatingCursor, int) ([]application.RatingCursor, error) {
		return nil, sentinel
	}, nil, log)
	if cursor != initial {
		t.Fatal("failed query advanced past unobserved candidates")
	}
	next := initial
	next.ContestID = "a0000000-0000-4000-8000-000000000002"
	ratingTick(context.Background(), &cursor, func(context.Context, application.RatingCursor, int) ([]application.RatingCursor, error) {
		return []application.RatingCursor{next}, nil
	}, func(context.Context, string) (domain.RatingApplication, error) {
		return domain.RatingApplication{}, sentinel
	}, log)
	if cursor != next {
		t.Fatal("failed application did not advance")
	}
	if observed.Len() != 2 {
		t.Fatalf("missing operational failures %d", observed.Len())
	}
	for _, entry := range observed.All() {
		text := entry.Message + fmt.Sprint(entry.ContextMap())
		if strings.Contains(text, "SENSITIVE") || strings.Contains(text, next.ContestID) {
			t.Fatal("private evidence or identities leaked")
		}
		if entry.ContextMap()["outcome"] != "retry" {
			t.Fatal("failure not identified as pending retry")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	ratingTick(ctx, &cursor, func(context.Context, application.RatingCursor, int) ([]application.RatingCursor, error) {
		t.Fatal("queried after cancellation")
		return nil, nil
	}, nil, log)
	ctx, cancel = context.WithCancel(context.Background())
	calls := 0
	ratingTick(ctx, &cursor, func(context.Context, application.RatingCursor, int) ([]application.RatingCursor, error) {
		return []application.RatingCursor{initial, next}, nil
	}, func(context.Context, string) (domain.RatingApplication, error) {
		calls++
		cancel()
		return domain.RatingApplication{}, ctx.Err()
	}, log)
	if calls != 1 || cursor != initial {
		t.Fatalf("continued after cancellation calls%d cursor%+v", calls, cursor)
	}
	if observed.Len() != 2 {
		t.Fatal("shutdown cancellation logged as application failure")
	}
}
