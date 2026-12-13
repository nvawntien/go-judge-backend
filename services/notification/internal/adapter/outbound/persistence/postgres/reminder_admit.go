package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

// AdmissionClock is supplied by the trusted clock monitor, never by a request.
// There is deliberately no default or fallback to an unverified local clock.
type AdmissionClock struct {
	CheckedAt, ValidUntil time.Time
	Skew                  time.Duration
}

type AdmissionResult struct {
	InboxID             uuid.UUID
	AdmittedAt, Cutoff  time.Time
	LateAcknowledgement bool
}

func (h AdmissionClock) bounds(now, deadline time.Time) (time.Duration, error) {
	if h.Skew <= 0 || h.Skew >= 30*time.Second || h.CheckedAt.IsZero() || !h.ValidUntil.After(h.CheckedAt) || h.ValidUntil.Sub(h.CheckedAt) > 30*time.Second {
		return 0, domain.ErrUnapproved
	}
	skew := ((h.Skew + time.Microsecond - 1) / time.Microsecond) * time.Microsecond
	if skew >= 30*time.Second || h.CheckedAt.After(now.Add(skew)) || !now.Add(skew).Before(earlierDeadline(h.ValidUntil, deadline)) {
		return 0, domain.ErrDeadline
	}
	return skew, nil
}

const admitInAppSQL = `SELECT inbox_id, admitted_at, cutoff FROM public.notification_admit_inapp(
 $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21)`

// AdmitInApp is not wired into runtime execution. The dedicated pool only has
// EXECUTE on the schema-six routine. The server performs the final admission.
// A failed COMMIT response always requires recovery on the original fence.
func AdmitInApp(ctx context.Context, writer *pgxpool.Pool, fact reminder.LogicalReminder, d entity.ReminderDecision, owner uuid.UUID, h AdmissionClock) (AdmissionResult, error) {
	var zero AdmissionResult
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	deadline, ok := ctx.Deadline()
	if !ok || writer == nil {
		return zero, domain.ErrUnapproved
	}
	reader, err := NewInAppPrimaryReader(writer, fact, d)
	if err != nil {
		return zero, err
	}
	d = reader.decision
	b, g := d.Binding, d.Grant
	f := b.Fence
	if owner != f.OwnerID || f.Generation != 1 || b.PredecessorID != uuid.Nil {
		return zero, domain.ErrStaleFence
	}
	deadline = deadline.UTC().Truncate(time.Microsecond)
	now := time.Now()
	skew, err := h.bounds(now, earlierDeadline(deadline, g.NotAfter, b.StartsAt))
	if err != nil {
		return zero, err
	}
	tx, err := writer.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.ReadCommitted})
	if err != nil {
		return zero, domain.ErrUnavailable
	}
	defer rollback(tx)
	var result AdmissionResult
	err = tx.QueryRow(ctx, admitInAppSQL, f.DeliveryID, f.AttemptID, owner, f.Generation, d.Revision,
		g.ID, g.AuthorizedAt, g.NotAfter.UTC().Truncate(time.Microsecond), b.RecipientID, b.ContestID,
		b.ScheduleRevision, b.ReminderID, b.StartsAt.UTC().Truncate(time.Microsecond), int16(b.StartsAt.Nanosecond()%1000),
		reader.event, reader.digest[:], fact.Fact.OccurredAt.UTC().Truncate(time.Microsecond), deadline,
		h.CheckedAt.UTC().Truncate(time.Microsecond), h.ValidUntil.UTC().Truncate(time.Microsecond), skew.Microseconds()).Scan(&result.InboxID, &result.AdmittedAt, &result.Cutoff)
	if err != nil {
		return zero, admissionFailure(ctx, err)
	}
	if result.InboxID == uuid.Nil || result.AdmittedAt.Before(g.AuthorizedAt) || result.Cutoff.After(earlierDeadline(deadline, g.NotAfter, b.StartsAt)) || !result.AdmittedAt.Add(skew).Before(earlierDeadline(result.Cutoff, h.ValidUntil)) {
		return zero, domain.ErrConflict
	}
	if err = ctx.Err(); err != nil {
		return zero, err
	}
	if tx.Commit(ctx) != nil {
		return zero, domain.ErrUnavailable
	}
	result.LateAcknowledgement = !time.Now().Before(result.Cutoff)
	return result, nil
}

func admissionFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		switch pg.Code {
		case "57014":
			return context.Canceled
		case "42501":
			return domain.ErrForbidden
		case "23514":
			if pg.Message == "expired Notification admission" {
				return domain.ErrDeadline
			}
			return domain.ErrConflict
		case "23505":
			return domain.ErrConflict
		}
	}
	return domain.ErrUnavailable
}
