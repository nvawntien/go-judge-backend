package digest_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

var (
	countSnapshot = uuid.MustParse("1583d89e-c6e3-4c99-bcf1-000000000001")
	directoryID   = uuid.MustParse("1583d89e-c6e3-4c99-bcf1-000000000002")
	firstReviewer = uuid.MustParse("1583d89e-c6e3-4c99-bcf1-000000000003")
	otherReviewer = uuid.MustParse("1583d89e-c6e3-4c99-bcf1-000000000004")
)

func TestDigestFanoutFreezesEvidenceAndResumes(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	store := newBatchStore(clock)
	lock := newTestLock()
	scheduler := newScheduler(t, clock, lock)
	countCalls, pageCalls := 0, 0
	var directoryRequest uuid.UUID
	counts := countReader(func(ctx context.Context, id uuid.UUID, due time.Time) (digest.CountsEvidence, error) {
		countCalls++
		return fixedCounts(1<<53-1, 3).Snapshot(ctx, id, due)
	})
	directory := directoryReader(func(_ context.Context, request, snapshot uuid.UUID, due time.Time, token string) (digest.DirectoryPage, error) {
		pageCalls++
		if token == "" {
			if snapshot != uuid.Nil || request == uuid.Nil {
				t.Fatal("wrong initial directory request")
			}
			directoryRequest = request
			page := pageFor(request, due, firstReviewer)
			page.Complete, page.NextToken = false, "next"
			return page, nil
		}
		if token != "next" || snapshot != directoryID || request != directoryRequest {
			t.Fatal("continuation changed directory binding")
		}
		if len(store.attempted) != 0 {
			t.Fatal("fanout started before directory completion")
		}
		return pageFor(request, due, otherReviewer), nil
	})
	store.beforeCommit = func(_ digest.Run, key digest.RecipientKey) error {
		if key.RecipientID == otherReviewer {
			return domain.ErrUnavailable
		}
		return nil
	}
	runFanout(t, digest.NewFanout(scheduler, counts, directory, store), domain.ErrUnavailable)
	batch := store.batches[dailyKey.Date]
	if countCalls != 1 || pageCalls != 2 || len(store.notices) != 1 ||
		batch.Counts == nil || batch.Directory == nil || !slices.Equal(batch.Directory.Recipients, []uuid.UUID{firstReviewer, otherReviewer}) {
		t.Fatal("count evidence, complete recipients, or partial progress was not retained")
	}
	first := store.notices[recipientKey(firstReviewer)]
	store.beforeCommit = nil
	clock.Advance(time.Minute)
	restarted := digest.NewFanout(newScheduler(t, clock, lock), unavailableCounts, unavailableDirectory, store)
	runFanout(t, restarted, nil)
	runFanout(t, restarted, nil)
	if len(store.notices) != 2 || len(store.attempted) != 2 || store.notices[recipientKey(firstReviewer)] != first {
		t.Fatal("restart lost progress or duplicated an effect")
	}
	for key, notice := range store.notices {
		if store.versions[key.RecipientID] != 1 || notice.effect.Kind != entity.ModeratorDigest || notice.effect.Channel != string(entity.InApp) ||
			notice.effect.Reference != (entity.Reference{BatchDate: dailyKey.Date, ProblemCount: 1<<53 - 1, QuizCount: 3}) {
			t.Fatal("wrong version increment or count-only effect")
		}
	}
}

func TestDigestFanoutDistinguishesUnavailableZeroAndEmpty(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	scheduler := newScheduler(t, clock, newTestLock())
	store := newBatchStore(clock)
	runFanout(t, digest.NewFanout(scheduler, unavailableCounts, unavailableDirectory, store), domain.ErrUnavailable)
	if len(store.batches) != 0 {
		t.Fatal("count outage closed the day")
	}
	clock.Advance(5 * time.Second)
	runFanout(t, digest.NewFanout(scheduler, fixedCounts(0, 0), unavailableDirectory, store), nil)
	if batch := store.batches[dailyKey.Date]; batch.Counts == nil || batch.Counts.Problems != 0 || batch.Counts.Quizzes != 0 || batch.Directory != nil {
		t.Fatal("the successful zero count did not close the day")
	}
	runFanout(t, digest.NewFanout(scheduler, unavailableCounts, unavailableDirectory, store), nil)
	if len(store.attempted) != 0 {
		t.Fatal("zero count produced a notice")
	}

	empty := newBatchStore(clock)
	runFanout(t, digest.NewFanout(scheduler, fixedCounts(6, 1), fixedDirectory(), empty), nil)
	clock.Advance(10 * time.Minute)
	runFanout(t, digest.NewFanout(scheduler, unavailableCounts, unavailableDirectory, empty), nil)
	if batch := empty.batches[dailyKey.Date]; batch.Directory == nil || len(batch.Directory.Recipients) != 0 || len(empty.attempted) != 0 {
		t.Fatal("complete empty directory did not close fanout without effects")
	}
}

func TestDigestFanoutRejectsInvalidCountEvidence(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*digest.CountsEvidence)
		want   error
	}{
		{"overflow", func(s *digest.CountsEvidence) { s.Problems = 1 << 53 }, domain.ErrConflict},
		{"negative", func(s *digest.CountsEvidence) { s.Quizzes = -1 }, domain.ErrConflict},
		{"wrong request", func(s *digest.CountsEvidence) { s.RequestID = uuid.Nil }, domain.ErrConflict},
		{"wrong date", func(s *digest.CountsEvidence) { s.DueAt = s.DueAt.Add(-24 * time.Hour) }, domain.ErrConflict},
		{"wrong expiry", func(s *digest.CountsEvidence) { s.ExpiresAt = s.DueAt.Add(time.Second) }, domain.ErrConflict},
		{"invalid observation", func(s *digest.CountsEvidence) { s.ObservedAt = s.DueAt.Add(-time.Nanosecond) }, domain.ErrConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			clock := testkit.NewClock(dueUTC.Add(time.Second))
			store := newBatchStore(clock)
			counts := countReader(func(ctx context.Context, id uuid.UUID, due time.Time) (digest.CountsEvidence, error) {
				snapshot, _ := fixedCounts(1, 2).Snapshot(ctx, id, due)
				test.change(&snapshot)
				return snapshot, nil
			})
			runFanout(t, digest.NewFanout(newScheduler(t, clock, newTestLock()), counts, unavailableDirectory, store), test.want)
			if len(store.batches) != 0 || len(store.attempted) != 0 {
				t.Fatal("invalid count evidence propagated to storage")
			}
		})
	}
}

func TestDigestFanoutRejectsIncompleteOrInvalidDirectory(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*digest.DirectoryPage) error
		want   error
	}{
		{"source outage", func(*digest.DirectoryPage) error { return domain.ErrUnavailable }, domain.ErrUnavailable},
		{"incomplete", func(p *digest.DirectoryPage) error { p.Complete = false; return nil }, domain.ErrConflict},
		{"expired metadata", func(p *digest.DirectoryPage) error { p.ExpiresAt = dueUTC; return nil }, domain.ErrConflict},
		{"different generation", func(p *digest.DirectoryPage) error { p.SnapshotID = countSnapshot; return nil }, domain.ErrConflict},
		{"changed observation", func(p *digest.DirectoryPage) error { p.ObservedAt = p.ObservedAt.Add(time.Nanosecond); return nil }, domain.ErrConflict},
		{"duplicate recipient across pages", func(p *digest.DirectoryPage) error { p.Recipients = []uuid.UUID{firstReviewer}; return nil }, domain.ErrConflict},
		{"changed expiry", func(p *digest.DirectoryPage) error { p.ExpiresAt = p.ExpiresAt.Add(time.Second); return nil }, domain.ErrConflict},
		{"cycle", func(p *digest.DirectoryPage) error { p.Complete, p.NextToken = false, "next"; return nil }, domain.ErrConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			clock := testkit.NewClock(dueUTC)
			store := newBatchStore(clock)
			directory := directoryReader(func(_ context.Context, request, _ uuid.UUID, due time.Time, token string) (digest.DirectoryPage, error) {
				page := pageFor(request, due, firstReviewer)
				if token == "" {
					page.Complete, page.NextToken = false, "next"
					return page, nil
				}
				page.Recipients = []uuid.UUID{otherReviewer}
				err := test.change(&page)
				return page, err
			})
			runFanout(t, digest.NewFanout(newScheduler(t, clock, newTestLock()), fixedCounts(1, 2), directory, store), test.want)
			if batch := store.batches[dailyKey.Date]; batch.Counts == nil || batch.Directory != nil || len(store.attempted) != 0 {
				t.Fatal("partial, mixed, or expired directory produced a frozen population or effect")
			}
		})
	}
}

func TestDigestFanoutDoesNotReplaceFrozenDirectoryAtCutoff(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	store := newBatchStore(clock)
	scheduler := newScheduler(t, clock, newTestLock())
	store.beforeCommit = func(digest.Run, digest.RecipientKey) error { return domain.ErrUnavailable }
	runFanout(t, digest.NewFanout(scheduler, fixedCounts(1, 2), fixedDirectory(firstReviewer), store), domain.ErrUnavailable)
	clock.Advance(15 * time.Minute)
	store.beforeCommit = nil
	restarted := digest.NewFanout(scheduler, unavailableCounts, fixedDirectory(otherReviewer), store)
	if started, err := restarted.RunDue(t.Context()); started || err != nil {
		t.Fatalf("cutoff started = %v, err = %v", started, err)
	}
	if got := store.batches[dailyKey.Date].Directory.Recipients; !slices.Equal(got, []uuid.UUID{firstReviewer}) || len(store.attempted) != 0 {
		t.Fatal("expired frozen evidence was used or replaced")
	}
}

func TestDigestFanoutLockLossStopsNewEffects(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	store := newBatchStore(clock)
	lock := newTestLock()
	scheduler := newScheduler(t, clock, lock)
	store.beforeCommit = func(_ digest.Run, key digest.RecipientKey) error {
		if key.RecipientID == otherReviewer {
			lock.lose(t, dailyKey)
		}
		return nil
	}
	runFanout(t, digest.NewFanout(scheduler, fixedCounts(1, 2), fixedDirectory(firstReviewer, otherReviewer), store), domain.ErrStaleFence)
	if len(store.notices) != 1 || len(store.attempted) != 1 {
		t.Fatal("lock loss admitted a second effect or removed the committed one")
	}
	store.beforeCommit = nil
	runFanout(t, digest.NewFanout(newScheduler(t, clock, lock), unavailableCounts, unavailableDirectory, store), nil)
	if len(store.notices) != 2 || store.versions[firstReviewer] != 1 || store.versions[otherReviewer] != 1 {
		t.Fatal("new run failed to resume without duplicate effects")
	}
}

func TestDigestFanoutCutoffDuringWriteLeavesEarlierCommit(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	store := newBatchStore(clock)
	store.beforeCommit = func(_ digest.Run, key digest.RecipientKey) error {
		if key.RecipientID == otherReviewer {
			clock.Advance(cutoffUTC.Sub(dueUTC))
		}
		return nil
	}
	fanout := digest.NewFanout(newScheduler(t, clock, newTestLock()), fixedCounts(1, 2), fixedDirectory(firstReviewer, otherReviewer), store)
	runFanout(t, fanout, domain.ErrDeadline)
	if len(store.attempted) != 1 || len(store.notices) != 1 || store.versions[firstReviewer] != 1 {
		t.Fatal("cutoff allowed a new effect or removed committed history")
	}
	if got, err := fanout.Recover(t.Context(), recipientKey(firstReviewer)); err != nil || got.TargetID == uuid.Nil {
		t.Fatalf("earlier commit not recoverable at cutoff: %+v, %v", got, err)
	}
}

func TestDigestFanoutRecoversOnlyExistingCommitsAfterCutoff(t *testing.T) {
	for _, test := range []struct {
		name      string
		committed bool
	}{{"lost committed reply", true}, {"proved rollback", false}} {
		t.Run(test.name, func(t *testing.T) {
			clock := testkit.NewClock(dueUTC)
			store := newBatchStore(clock)
			lock := newTestLock()
			firstKey := recipientKey(firstReviewer)
			lastKey := recipientKey(otherReviewer)
			store.lostReply[firstKey] = test.committed
			fanout := digest.NewFanout(newScheduler(t, clock, lock), fixedCounts(1, 2), fixedDirectory(firstReviewer, otherReviewer), store)
			runFanout(t, fanout, digest.ErrCommitUnresolved)
			restarted := digest.NewFanout(newScheduler(t, clock, lock), unavailableCounts, unavailableDirectory, store)
			runFanout(t, restarted, digest.ErrCommitUnresolved)
			clock.Advance(15 * time.Minute)
			if started, err := restarted.RunDue(t.Context()); started || err != nil {
				t.Fatalf("cutoff started = %v, err = %v", started, err)
			}
			if _, err := restarted.Recover(t.Context(), firstKey); !errors.Is(err, digest.ErrCommitUnresolved) {
				t.Fatalf("unknown outcome was settled without primary evidence: %v", err)
			}
			delete(store.resolving, firstKey) // The primary has resolved/fenced the in-flight transaction.
			got, err := restarted.Recover(t.Context(), firstKey)
			if err != nil || got.Exists != test.committed || got.TargetID != store.notices[firstKey].commit.TargetID || !got.ObservedAt.Equal(cutoffUTC) {
				t.Fatalf("recovery = %+v, err = %v", got, err)
			}
			clock.Advance(24 * time.Hour)
			if missing, err := restarted.Recover(t.Context(), lastKey); missing.TargetID != uuid.Nil || err != nil || len(store.attempted) != 1 {
				t.Fatal("recovering the prior date created a missing effect")
			}
		})
	}
}

func TestDigestFanoutRetryKeepsTargetAfterProvedRollback(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	store := newBatchStore(clock)
	key := recipientKey(firstReviewer)
	store.lostReply[key] = false
	scheduler := newScheduler(t, clock, newTestLock())
	fanout := digest.NewFanout(scheduler, fixedCounts(1, 2), fixedDirectory(firstReviewer), store)
	runFanout(t, fanout, digest.ErrCommitUnresolved)
	delete(store.resolving, key)
	runFanout(t, fanout, nil)
	if len(store.attempted) != 2 || store.attempted[0] != store.attempted[1] || store.versions[firstReviewer] != 1 {
		t.Fatal("a proved rollback changed the target or duplicated the effect")
	}
}

func TestDigestFanoutConcurrentControllers(t *testing.T) {
	clock := testkit.NewClock(dueUTC)
	store := newBatchStore(clock)
	lock := newTestLock()
	entered, finish := make(chan struct{}), make(chan struct{})
	counts := countReader(func(ctx context.Context, id uuid.UUID, due time.Time) (digest.CountsEvidence, error) {
		close(entered)
		select {
		case <-finish:
			return fixedCounts(1, 2).Snapshot(ctx, id, due)
		case <-ctx.Done():
			return digest.CountsEvidence{}, ctx.Err()
		}
	})
	first := digest.NewFanout(newScheduler(t, clock, lock), counts, fixedDirectory(firstReviewer), store)
	second := digest.NewFanout(newScheduler(t, clock, lock), unavailableCounts, unavailableDirectory, store)
	result := make(chan runResult, 1)
	go func() {
		started, err := first.RunDue(t.Context())
		result <- runResult{started, err}
	}()
	select {
	case <-entered:
	case early := <-result:
		t.Fatalf("first controller returned early: %+v", early)
	}
	if started, err := second.RunDue(t.Context()); started || err != nil {
		t.Fatalf("competing controller started = %v, err = %v", started, err)
	}
	close(finish)
	if got := <-result; !got.started || got.err != nil || len(store.notices) != 1 {
		t.Fatalf("expected one notification from the lock owner: %+v", got)
	}
	runFanout(t, second, nil)
	if len(store.attempted) != 1 || store.versions[firstReviewer] != 1 {
		t.Fatal("reacquiring the daily lock duplicated an effect")
	}
}

type countReader func(context.Context, uuid.UUID, time.Time) (digest.CountsEvidence, error)

func (f countReader) Snapshot(ctx context.Context, id uuid.UUID, due time.Time) (digest.CountsEvidence, error) {
	return f(ctx, id, due)
}

type directoryReader func(context.Context, uuid.UUID, uuid.UUID, time.Time, string) (digest.DirectoryPage, error)

func (f directoryReader) ListSnapshot(ctx context.Context, request, snapshot uuid.UUID, due time.Time, token string) (digest.DirectoryPage, error) {
	return f(ctx, request, snapshot, due, token)
}

var unavailableCounts countReader = func(context.Context, uuid.UUID, time.Time) (digest.CountsEvidence, error) {
	return digest.CountsEvidence{}, domain.ErrUnavailable
}

var unavailableDirectory directoryReader = func(context.Context, uuid.UUID, uuid.UUID, time.Time, string) (digest.DirectoryPage, error) {
	return digest.DirectoryPage{}, domain.ErrUnavailable
}

func fixedCounts(problems, quizzes int64) countReader {
	return func(_ context.Context, request uuid.UUID, due time.Time) (digest.CountsEvidence, error) {
		return digest.CountsEvidence{CountsSnapshot: entity.CountsSnapshot{ID: countSnapshot, RequestID: request, DueAt: due, ExpiresAt: due.Add(15 * time.Minute), Problems: problems, Quizzes: quizzes}, ObservedAt: due.Add(time.Nanosecond)}, nil
	}
}

func fixedDirectory(recipients ...uuid.UUID) directoryReader {
	return func(_ context.Context, request, _ uuid.UUID, due time.Time, _ string) (digest.DirectoryPage, error) {
		return pageFor(request, due, recipients...), nil
	}
}

func pageFor(request uuid.UUID, due time.Time, recipients ...uuid.UUID) digest.DirectoryPage {
	return digest.DirectoryPage{RecipientPage: entity.RecipientPage{SnapshotID: directoryID, RequestID: request, DueAt: due, ExpiresAt: due.Add(15 * time.Minute), Recipients: recipients, Complete: true}, ObservedAt: due.Add(2 * time.Nanosecond)}
}

func recipientKey(id uuid.UUID) digest.RecipientKey {
	return digest.RecipientKey{Date: dailyKey.Date, RecipientID: id}
}

func runFanout(t *testing.T, fanout *digest.Fanout, want error) {
	t.Helper()
	if started, err := fanout.RunDue(t.Context()); !started || !errors.Is(err, want) {
		t.Fatalf("run started = %v, err = %v, want %v", started, err, want)
	}
}
