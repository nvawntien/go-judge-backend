package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// DeadlineBounds has no production defaults. A stale observation cannot
// authorize even the clock check.
type DeadlineBounds struct {
	ValidUntil           time.Time
	Skew, Commit, Cancel time.Duration
}

// ProbeDeadline samples the locked primary without writing an effect. Its
// result is not a reusable permit and intentionally does not implement Admit.
func (s InAppAdmission) ProbeDeadline(ctx context.Context, fact reminder.LogicalReminder, d entity.ReminderDecision, bounds DeadlineBounds) (time.Duration, error) {
	cutoff, ok := ctx.Deadline()
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if !ok || bounds.Skew <= 0 || bounds.Commit <= 0 || bounds.Cancel <= 0 || bounds.ValidUntil.IsZero() {
		return 0, domain.ErrUnapproved
	}
	if s.Pool == nil {
		return 0, domain.ErrUnavailable
	}
	reader, err := NewInAppPrimaryReader(s.Pool, fact, d)
	if err != nil {
		return 0, err
	}
	grant := reader.decision.Grant
	cutoff = earlierDeadline(cutoff, grant.NotAfter, grant.StartsAt, bounds.ValidUntil)
	start := time.Now()
	if !start.Before(cutoff) {
		return 0, domain.ErrDeadline
	}
	ctx, cancel := context.WithDeadline(ctx, cutoff)
	defer cancel()
	var sample, lease, before time.Time
	err = s.withAttempt(ctx, d.Binding, func(tx pgx.Tx) error {
		f := d.Binding.Fence
		state, err := lockInAppDelivery(ctx, tx, fact, f.DeliveryID)
		if err != nil {
			return err
		}
		if state != "claimed" {
			return domain.ErrStaleFence
		}
		before = time.Now()
		err = tx.QueryRow(ctx, `SELECT clock_timestamp(), d.lease_until
 FROM public.channel_deliveries d JOIN public.delivery_attempts a ON a.delivery_id=d.id
 WHERE d.id=$1 AND a.id=$2 AND a.decision='granted' AND a.decision_revision=$3
 AND a.authorization_id=$4 AND a.authorized_at=$5 AND a.not_after=$6
 AND NOT EXISTS(SELECT 1 FROM public.inbox_items WHERE delivery_id=d.id)`,
			f.DeliveryID, f.AttemptID, d.Revision, grant.ID, grant.AuthorizedAt, grant.NotAfter.Truncate(time.Microsecond)).Scan(&sample, &lease)
		if err != nil {
			return admissionError(err)
		}
		return nil
	})
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	if err != nil {
		return 0, err
	}
	return deadlineHeadroom(start, before, time.Now(), sample, grant.AuthorizedAt, lease, cutoff, bounds)
}

func earlierDeadline(first time.Time, others ...time.Time) time.Time {
	for _, v := range others {
		if v.Before(first) {
			first = v
		}
	}
	return first
}

func deadlineHeadroom(start, before, end, sample, authorized, lease, cutoff time.Time, b DeadlineBounds) (time.Duration, error) {
	// Strip monotonic readings for wall-clock comparisons, but use the
	// monotonic elapsed durations to charge lock wait and the full round trip.
	elapsed, roundTrip := end.Sub(start), end.Sub(before)
	if b.Skew <= 0 || elapsed < 0 || roundTrip < 0 || roundTrip > elapsed || sample.Before(authorized) ||
		sample.Before(before.UTC().Add(-b.Skew)) || sample.After(end.UTC().Add(b.Skew)) ||
		before.UTC().Sub(start.UTC().Add(before.Sub(start))).Abs() > b.Skew ||
		end.UTC().Sub(start.UTC().Add(elapsed)).Abs() > b.Skew {
		return 0, domain.ErrUnavailable
	}
	limit := earlierDeadline(cutoff, lease, b.ValidUntil)
	if !limit.After(start.UTC()) || !limit.After(end.UTC()) || !limit.After(sample) {
		return 0, domain.ErrDeadline
	}
	remaining := min(limit.Sub(start.UTC())-elapsed, limit.Sub(end.UTC()), limit.Sub(sample)-roundTrip)
	// Subtract separately so a large bound cannot overflow into a positive allowance.
	for _, margin := range []time.Duration{b.Skew, b.Commit, b.Cancel} {
		if margin <= 0 || remaining <= margin {
			return 0, domain.ErrDeadline
		}
		remaining -= margin
	}
	return remaining, nil
}
