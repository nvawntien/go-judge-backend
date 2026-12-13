package digest

import (
	"bytes"
	"context"
	"unicode/utf8"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
)

const maxPages = 100

func (f *Fanout) prepareCounts(run Run, frozen *CountsEvidence) (CountsEvidence, error) {
	window := run.Window()
	request := dailyID(window.Date, string(CountsSource))
	if frozen != nil {
		return *frozen, validateCounts(window, request, *frozen)
	}
	counts, err := readSource(run, f.store, CountsSource, "", func(ctx context.Context, id uuid.UUID) (CountsEvidence, error) {
		return f.counts.Snapshot(ctx, id, window.DueAt.UTC())
	})
	if err != nil {
		return CountsEvidence{}, err
	}
	if err := validateCounts(window, request, counts); err != nil {
		return CountsEvidence{}, err
	}
	if err := run.Admit(); err != nil {
		return CountsEvidence{}, err
	}
	return counts, f.store.FreezeCounts(run, counts)
}

func validateCounts(window Window, request uuid.UUID, counts CountsEvidence) error {
	if counts.ID == uuid.Nil || counts.RequestID != request || !counts.DueAt.Equal(window.DueAt) ||
		counts.Problems < 0 || counts.Quizzes < 0 || counts.Problems > MaxExactCount || counts.Quizzes > MaxExactCount {
		return domain.ErrConflict
	}
	return window.ValidateObservation(counts.ObservedAt, counts.ExpiresAt)
}

func (f *Fanout) prepareDirectory(run Run, counts CountsEvidence, frozen *DirectorySnapshot) (DirectorySnapshot, error) {
	window := run.Window()
	request := dailyID(window.Date, string(DirectorySource))
	if frozen != nil {
		if frozen.SnapshotID == uuid.Nil || frozen.RequestID != request || !frozen.DueAt.Equal(window.DueAt) ||
			len(frozen.Recipients) > maxPages*MaxPageSize {
			return DirectorySnapshot{}, domain.ErrConflict
		}
		if err := window.ValidateObservation(frozen.ObservedAt, frozen.ExpiresAt); err != nil {
			return DirectorySnapshot{}, err
		}
		for i, recipient := range frozen.Recipients {
			if recipient == uuid.Nil || (i > 0 && compareRecipients(frozen.Recipients[i-1], recipient) >= 0) {
				return DirectorySnapshot{}, domain.ErrConflict
			}
		}
		return *frozen, nil
	}
	snapshot, err := f.collectDirectory(run, request)
	if err != nil {
		return DirectorySnapshot{}, err
	}
	if err := run.Admit(); err != nil {
		return DirectorySnapshot{}, err
	}
	return snapshot, f.store.FreezeDirectory(run, counts.ID, snapshot)
}

func (f *Fanout) collectDirectory(run Run, request uuid.UUID) (DirectorySnapshot, error) {
	window := run.Window()
	due := window.DueAt.UTC()
	snapshot := DirectorySnapshot{RequestID: request, DueAt: due}
	seenTokens := make(map[string]struct{})
	var token string
	for pageNumber := range maxPages {
		page, err := readSource(run, f.store, DirectorySource, token, func(ctx context.Context, id uuid.UUID) (DirectoryPage, error) {
			return f.directory.ListSnapshot(ctx, id, snapshot.SnapshotID, due, token)
		})
		if err != nil {
			return DirectorySnapshot{}, err
		}
		if page.SnapshotID == uuid.Nil || page.RequestID != request || !page.DueAt.Equal(due) ||
			len(page.Recipients) > MaxPageSize || page.Complete != (page.NextToken == "") ||
			len(page.NextToken) > MaxPageTokenBytes || !utf8.ValidString(page.NextToken) {
			return DirectorySnapshot{}, domain.ErrConflict
		}
		if err := window.ValidateObservation(page.ObservedAt, page.ExpiresAt); err != nil {
			return DirectorySnapshot{}, err
		}
		if pageNumber == 0 {
			snapshot.SnapshotID, snapshot.ObservedAt, snapshot.ExpiresAt = page.SnapshotID, page.ObservedAt, page.ExpiresAt
		} else if page.SnapshotID != snapshot.SnapshotID || !page.ObservedAt.Equal(snapshot.ObservedAt) || !page.ExpiresAt.Equal(snapshot.ExpiresAt) {
			return DirectorySnapshot{}, domain.ErrConflict
		}
		for _, recipient := range page.Recipients {
			n := len(snapshot.Recipients)
			if recipient == uuid.Nil || (n != 0 && compareRecipients(snapshot.Recipients[n-1], recipient) >= 0) {
				return DirectorySnapshot{}, domain.ErrConflict
			}
			snapshot.Recipients = append(snapshot.Recipients, recipient)
		}
		if page.Complete {
			return snapshot, nil
		}
		if _, repeated := seenTokens[page.NextToken]; repeated {
			return DirectorySnapshot{}, domain.ErrConflict
		}
		token = page.NextToken
		seenTokens[token] = struct{}{}
	}
	return DirectorySnapshot{}, domain.ErrUnavailable
}

func compareRecipients(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) }
