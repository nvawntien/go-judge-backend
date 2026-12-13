package postgres

import (
	"context"
	"math"
	"testing"
	"time"

	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

func TestDeadlineHeadroom(t *testing.T) {
	const ms = time.Millisecond
	start := time.Unix(1700000000, 0).UTC()
	before, end := start.Add(400*ms), start.Add(450*ms)
	sample := before.Add(10 * ms)
	b := DeadlineBounds{start.Add(time.Second), 10 * ms, 100 * ms, 40 * ms}
	limit := start.Add(610 * ms)
	for _, tc := range []struct {
		name              string
		db, lease, caller time.Time
		want              time.Duration
		failure           error
	}{
		{"lock and round trip", sample, limit, limit, 0, domain.ErrDeadline},
		{"exclusive nanosecond", sample, limit.Add(1), limit.Add(1), 1, nil},
		{"lease", sample, limit, limit.Add(ms), 0, domain.ErrDeadline},
		{"caller", sample, limit.Add(ms), limit, 0, domain.ErrDeadline},
		{"validity", sample, start.Add(time.Minute), start.Add(time.Minute), 390 * ms, nil},
		{"late clock", end.Add(10*ms + 1), limit, limit, 0, domain.ErrUnavailable},
		{"early clock", before.Add(-10*ms - 1), limit, limit, 0, domain.ErrUnavailable},
		{"zero lease", sample, time.Time{}, limit, 0, domain.ErrDeadline},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := deadlineHeadroom(start, before, end, tc.db, start, tc.lease, tc.caller, b)
			if got != tc.want || err != tc.failure {
				t.Fatalf("got %v, %v", got, err)
			}
		})
	}
	if _, err := deadlineHeadroom(start, before, end, sample, sample.Add(1), limit, limit, b); err != domain.ErrUnavailable {
		t.Fatal("pre-authorization clock")
	}
	b.Commit = time.Duration(math.MaxInt64)
	if _, err := deadlineHeadroom(start, before, end, sample, start, limit, limit, b); err != domain.ErrDeadline {
		t.Fatal("margin overflow")
	}
}

func TestDeadlineProbeRefusesUnboundedOrCancelledCall(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	for _, want := range []error{domain.ErrUnapproved, context.Canceled} {
		if got, err := (InAppAdmission{}).ProbeDeadline(ctx, reminder.LogicalReminder{}, entity.ReminderDecision{}, DeadlineBounds{}); got != 0 || err != want {
			t.Fatalf("%v %v", got, err)
		}
		cancel()
	}
}
