package digest_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/testkit"
)

func TestDigestSnapshotObservedAtRoundTripAndReplay(t *testing.T) {
	clock := testkit.NewClock(dueUTC.Add(time.Second))
	lock := newTestLock()
	var store digest.BatchStore = newBatchStore(clock)
	countsAt := dueUTC.Add(123456789 * time.Nanosecond)
	directoryAt := dueUTC.Add(234567891 * time.Nanosecond)

	var counts digest.CountsEvidence
	var directory digest.DirectorySnapshot
	run := func(work func(digest.Run) error) {
		t.Helper()
		// Reacquire the date lease each time, as a restarted controller would.
		scheduler := newScheduler(t, clock, lock)
		if started, err := scheduler.RunDue(t.Context(), work); !started || err != nil {
			t.Fatalf("snapshot probe started = %v, err = %v", started, err)
		}
	}
	run(func(active digest.Run) error {
		countRequest, err := store.PrepareRequest(active.Context(), active, digest.CountsSource)
		if err != nil {
			return err
		}
		counts, err = fixedCounts(2, 1).Snapshot(active.Context(), countRequest, dueUTC)
		if err != nil {
			return err
		}
		counts.ObservedAt = countsAt
		if err := store.FreezeCounts(active, counts); err != nil {
			return err
		}

		directoryRequest, err := store.PrepareRequest(active.Context(), active, digest.DirectorySource)
		if err != nil {
			return err
		}
		directory = digest.DirectorySnapshot{
			SnapshotID: directoryID, RequestID: directoryRequest, DueAt: dueUTC,
			ObservedAt: directoryAt, ExpiresAt: cutoffUTC, Recipients: []uuid.UUID{firstReviewer},
		}
		return store.FreezeDirectory(active, counts.ID, directory)
	})

	checkReadback := func(active digest.Run) error {
		t.Helper()
		batch, err := store.Load(active)
		if err != nil {
			return err
		}
		if batch.Counts == nil || !batch.Counts.ObservedAt.Equal(countsAt) ||
			batch.Counts.ID != counts.ID || batch.Counts.RequestID != counts.RequestID ||
			!batch.Counts.DueAt.Equal(counts.DueAt) || !batch.Counts.ExpiresAt.Equal(counts.ExpiresAt) ||
			batch.Counts.Problems != counts.Problems || batch.Counts.Quizzes != counts.Quizzes ||
			batch.Directory == nil || !batch.Directory.ObservedAt.Equal(directoryAt) ||
			batch.Directory.SnapshotID != directory.SnapshotID || batch.Directory.RequestID != directory.RequestID ||
			!batch.Directory.DueAt.Equal(directory.DueAt) || !batch.Directory.ExpiresAt.Equal(directory.ExpiresAt) ||
			!slices.Equal(batch.Directory.Recipients, directory.Recipients) {
			t.Fatal("snapshot reload lost immutable evidence or sub-microsecond observed_at")
		}
		return nil
	}

	run(func(active digest.Run) error {
		if err := checkReadback(active); err != nil {
			return err
		}
		if err := store.FreezeCounts(active, counts); err != nil {
			t.Fatalf("identical count snapshot replay: %v", err)
		}
		if err := store.FreezeDirectory(active, counts.ID, directory); err != nil {
			t.Fatalf("identical directory snapshot replay: %v", err)
		}

		// Both changed values share the original microsecond. Their native
		// values differ, so locally they remain distinguishable on replay.
		changedCounts := counts
		changedCounts.ObservedAt = countsAt.Add(time.Nanosecond)
		if err := store.FreezeCounts(active, changedCounts); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("changed count observation replay: %v", err)
		}
		changedDirectory := directory
		changedDirectory.ObservedAt = directoryAt.Add(time.Nanosecond)
		if err := store.FreezeDirectory(active, counts.ID, changedDirectory); !errors.Is(err, domain.ErrConflict) {
			t.Fatalf("changed directory observation replay: %v", err)
		}
		return checkReadback(active)
	})
}
