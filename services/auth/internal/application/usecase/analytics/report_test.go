package analytics

import (
	"context"
	"errors"
	"testing"
	"time"

	d "go-judge-system/services/auth/internal/domain/analytics"
)

type readerFunc func(context.Context, d.Interval) (d.Counts, error)

func (f readerFunc) ReadKPICounts(ctx context.Context, interval d.Interval) (d.Counts, error) {
	return f(ctx, interval)
}

func TestSourceReportValidationAndFailure(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC) }
	calls := 0
	reader := readerFunc(func(context.Context, d.Interval) (d.Counts, error) {
		calls++
		return d.Counts{AccountsCreated: 99}, errors.New("sensitive database diagnostics")
	})
	uc := NewSourceReport(reader, now)
	if _, err := uc.Execute(t.Context(), "bad"); !errors.Is(err, d.ErrInvalidMonth) || calls != 0 {
		t.Fatal("invalid month reached source")
	}
	report, err := uc.Execute(t.Context(), "2026-12")
	if err != d.ErrUnavailable || report != (d.Report{}) || calls != 1 {
		t.Fatal("source error escaped or became a report")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := uc.Execute(ctx, "2026-12"); !errors.Is(err, context.Canceled) || calls != 1 {
		t.Fatal("canceled call reached source")
	}
}

func TestSourceReportDeadlineAndCounts(t *testing.T) {
	now := time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC)
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	parent, _ := ctx.Deadline()
	uc := NewSourceReport(readerFunc(func(ctx context.Context, interval d.Interval) (d.Counts, error) {
		deadline, ok := ctx.Deadline()
		if !ok || deadline.After(parent) || !interval.EndExclusive.Equal(now) {
			t.Fatal("caller budget or snapshot cutoff lost")
		}
		return d.Counts{AccountsCreated: 9, FirstQualifyingMockCheckouts: 3}, nil
	}), func() time.Time { return now })
	got, err := uc.Execute(ctx, "2026-12")
	if err != nil || got.AccountsCreated != 9 || got.FirstQualifyingMockCheckouts != 3 || got.PremiumConversion.Available {
		t.Fatalf("wrong report: %+v %v", got, err)
	}
	uc.reader = readerFunc(func(ctx context.Context, _ d.Interval) (d.Counts, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > 2*time.Second {
			t.Fatal("missing two-second source bound")
		}
		return d.Counts{}, nil
	})
	if _, err := uc.Execute(t.Context(), "2026-12"); err != nil {
		t.Fatal(err)
	}
}
