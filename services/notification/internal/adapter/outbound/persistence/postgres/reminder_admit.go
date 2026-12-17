package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"go-judge-system/services/notification/internal/application/port/outbound"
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

// The dedicated pool only has
// EXECUTE on the schema-six routine. The server performs the final admission.
// A failed COMMIT response always requires recovery on the original fence.
func admitInApp(ctx context.Context, writer *pgxpool.Pool, reader *InAppPrimaryReader, fact reminder.LogicalReminder, owner uuid.UUID, h AdmissionClock) (AdmissionResult, error) {
	var zero AdmissionResult
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	deadline, ok := ctx.Deadline()
	if !ok || writer == nil {
		return zero, domain.ErrUnapproved
	}
	if reader == nil {
		return zero, domain.ErrUnapproved
	}
	d := reader.decision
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
	// Only the exact transaction, before attempting COMMIT, can prove an
	// acknowledged rollback. Close the fence with the independent primary pool.
	committing := false
	defer func() {
		if committing {
			return
		}
		work := stagedInAppEffect{tx: tx, reader: reader, fact: fact}
		_ = work.abortAndClose(context.WithoutCancel(ctx))
	}()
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
	committing = true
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

// SerializedInApp binds both ports to one immutable decision. Neither the
// probe nor a recovered grant can extend the caller's admission window.
type SerializedInApp struct {
	writer *pgxpool.Pool
	reader *InAppPrimaryReader
	fact   reminder.LogicalReminder
	health AdmissionClock
}

var _ outbound.InAppExecutor = (*SerializedInApp)(nil)
var _ outbound.DeadlineBarrier = (*SerializedInApp)(nil)

func NewSerializedInApp(primary, writer *pgxpool.Pool, fact reminder.LogicalReminder, decision entity.ReminderDecision, owner uuid.UUID, health AdmissionClock) (*SerializedInApp, error) {
	if writer == nil || writer == primary {
		return nil, domain.ErrUnapproved
	}
	reader, err := NewInAppPrimaryReader(primary, fact, decision)
	if err != nil {
		return nil, err
	}
	b := reader.decision.Binding
	if b.Fence.OwnerID != owner || b.Fence.Generation != 1 || b.PredecessorID != uuid.Nil {
		return nil, domain.ErrStaleFence
	}
	return &SerializedInApp{writer: writer, reader: reader, fact: fact, health: health}, nil
}

// Admit provides conservative scheduling headroom only. The routine rechecks
// the lease, clock and all deadlines after serializing the database writes.
func (s *SerializedInApp) Admit(ctx context.Context, cutoff time.Time) (time.Duration, error) {
	if s == nil || s.reader == nil {
		return 0, domain.ErrUnapproved
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	d := s.reader.decision
	now := time.Now()
	limit := earlierDeadline(cutoff, d.Grant.NotAfter, d.Binding.StartsAt, s.health.ValidUntil)
	if end, ok := ctx.Deadline(); ok {
		limit = earlierDeadline(limit, end)
	}
	limit = limit.UTC().Truncate(time.Microsecond)
	skew, err := s.health.bounds(now, limit)
	if err != nil {
		return 0, err
	}
	return limit.Sub(now) - skew, nil
}

func (s *SerializedInApp) CommitAuthorized(ctx context.Context, b entity.ReminderBinding, g entity.Grant, cutoff time.Time) (entity.OutcomeEvidence, error) {
	var zero entity.OutcomeEvidence
	if s == nil || s.reader == nil {
		return zero, domain.ErrUnapproved
	}
	d := s.reader.decision
	if b != d.Binding || g != *d.Grant {
		return zero, domain.ErrConflict
	}
	if _, err := s.Admit(ctx, cutoff); err != nil {
		return zero, err
	}
	bounded, cancel := context.WithDeadline(ctx, cutoff)
	defer cancel()
	if _, err := admitInApp(bounded, s.writer, s.reader, s.fact, b.Fence.OwnerID, s.health); err != nil {
		return zero, err
	}
	// Returning success requires the durable linked winner. On uncertainty only
	// primary recovery or ResumeInAppReport may proceed on the original fence.
	state, err := s.reader.RecoverPrimary(ctx, b.Fence)
	if err != nil {
		return zero, err
	}
	if state.Outcome == nil || state.Outcome.Outcome != entity.EffectCommitted {
		return zero, domain.ErrUnavailable
	}
	return *state.Outcome, nil
}

// AdmissionWriter obtains fresh trusted health for each serialized decision.
// No default clock, pool or authority is selected.
type AdmissionWriter struct {
	Primary, Writer *pgxpool.Pool
	Health          func(context.Context) (AdmissionClock, error)
}

func (w AdmissionWriter) AdmitDecision(ctx context.Context, fact reminder.LogicalReminder, d entity.ReminderDecision, owner uuid.UUID, cutoff time.Time) (entity.OutcomeEvidence, error) {
	if w.Health == nil || d.Grant == nil {
		return entity.OutcomeEvidence{}, domain.ErrUnapproved
	}
	health, err := w.Health(ctx)
	if err != nil {
		return entity.OutcomeEvidence{}, domain.ErrUnavailable
	}
	admission, err := NewSerializedInApp(w.Primary, w.Writer, fact, d, owner, health)
	if err != nil {
		return entity.OutcomeEvidence{}, err
	}
	return admission.CommitAuthorized(ctx, d.Binding, *d.Grant, cutoff)
}
