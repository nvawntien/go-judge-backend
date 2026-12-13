package domain

import (
	"testing"
	"time"
)

func TestScheduleConstructorPreservesFixedNinetyMinutePolicy(t *testing.T) {
	start := time.Date(2026, 12, 12, 13, 0, 0, 123, time.FixedZone("offset", 3*60*60))
	ids := []int64{1, 2, 3, 4}
	got := NewSchedule(start, ids)
	expectedStart := time.Date(2026, 12, 12, 10, 0, 0, 123, time.UTC)
	expectedEnd := time.Date(2026, 12, 12, 11, 30, 0, 123, time.UTC)
	if !got.StartsAt.Equal(expectedStart) || !got.EndsAt.Equal(expectedEnd) || got.StartsAt.Location() != time.UTC || got.EndsAt.Location() != time.UTC || got.Revision != 0 {
		t.Fatalf("unexpected owning schedule %+v", got)
	}
	ids[0] = 99
	if got.ProblemIDs[0] != 1 {
		t.Fatal("caller changed selected schedule through aliased IDs")
	}
}
