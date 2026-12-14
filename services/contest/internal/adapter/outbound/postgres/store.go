// Package postgres implements the owning Contest transaction over the candidate
// schema. A composition root must provide a database handle and publication writer.
package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

// RegistrationPublisher writes the permanent registration publication on the
// supplied transaction. It must not commit or publish to the broker itself.
type RegistrationPublisher func(context.Context, *sql.Tx, domain.RegistrationPublication) error

type Store struct {
	db                  *sql.DB
	publishRegistration RegistrationPublisher
	publishReminder     ReminderPublisher
	publishFinalization FinalizationPublisher
	publishRating       RatingPublisher
}

func New(db *sql.DB, publishRegistration RegistrationPublisher) *Store {
	return &Store{db: db, publishRegistration: publishRegistration}
}

var _ application.Store = (*Store)(nil)

func (s *Store) Transact(ctx context.Context, contestID string, fn func(application.Tx) error) error {
	if !domain.IsCanonicalUUID(contestID) {
		return application.ErrInvalid
	}
	dbtx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return application.ErrUnavailable
	}
	defer dbtx.Rollback()

	// Acquire the same anchor for missing and existing entities. A fresh
	// READ COMMITTED statement after acquisition sees the winner's commit.
	if _, err = dbtx.ExecContext(ctx,
		`SELECT pg_advisory_xact_lock(hashtextextended(($1::uuid)::text, 0))`, contestID,
	); err != nil {
		return application.ErrUnavailable
	}

	// A standby can also acquire advisory locks. Never observe a stale attempt.
	if err := VerifyWritablePrimary(ctx, dbtx); err != nil {
		return err
	}

	owned := &transaction{ctx: ctx, tx: dbtx, contestID: contestID, publish: s.publishRegistration, publishReminder: s.publishReminder, publishFinalization: s.publishFinalization, publishRating: s.publishRating}
	if err := fn(owned); err != nil {
		switch {
		case errors.Is(err, application.ErrForbidden):
			return application.ErrForbidden
		case errors.Is(err, application.ErrInvalid):
			return application.ErrInvalid
		case errors.Is(err, application.ErrConflict):
			return application.ErrConflict
		case errors.Is(err, application.ErrNotFound):
			return application.ErrNotFound
		default:
			return application.ErrUnavailable
		}
	}
	if err = dbtx.Commit(); err != nil {
		// Even a failing Commit response may mean the primary committed. The
		// caller must recover the same binding on a new primary transaction.
		return application.ErrUnavailable
	}
	return nil
}

type transaction struct {
	ctx                 context.Context
	tx                  *sql.Tx
	contestID           string
	publish             RegistrationPublisher
	publishReminder     ReminderPublisher
	publishFinalization FinalizationPublisher
	publishRating       RatingPublisher
}

var _ application.Tx = (*transaction)(nil)

func (t *transaction) Now() (time.Time, error) {
	var now time.Time
	// This samples the PostgreSQL wall clock after serialization. It is not
	// evidence of commit time. JSON evidence preserves full input precision.
	err := t.tx.QueryRowContext(t.ctx, `SELECT clock_timestamp()`).Scan(&now)
	return now.UTC(), err
}

func (t *transaction) Contest() (*domain.Contest, error) {
	return readBody[domain.Contest](t, `SELECT body FROM contests WHERE id = $1`, t.contestID)
}

func (t *transaction) SaveContest(contest domain.Contest) error {
	if contest.ID != t.contestID {
		return application.ErrConflict
	}
	return t.writeBody(contest, `INSERT INTO contests (id,current_revision,body)
		VALUES ($1,NULLIF($2::bigint,0),$3::jsonb)
		ON CONFLICT (id) DO UPDATE SET current_revision=EXCLUDED.current_revision, body=EXCLUDED.body`,
		t.contestID, contest.CurrentRevision)
}

func (t *transaction) Schedule(revision int64) (*domain.Schedule, error) {
	return readBody[domain.Schedule](t, `SELECT body FROM contest_schedules WHERE contest_id=$1 AND revision=$2`,
		t.contestID, revision)
}

func (t *transaction) InsertSchedule(schedule domain.Schedule) error {
	return t.writeBody(schedule, `INSERT INTO contest_schedules (contest_id,revision,body) VALUES ($1,$2,$3::jsonb)`,
		t.contestID, schedule.Revision)
}

func (t *transaction) Registration(userID string) (*domain.Registration, error) {
	return readBody[domain.Registration](t, `SELECT body FROM contest_registrations WHERE contest_id=$1 AND user_id=$2`,
		t.contestID, userID)
}

func (t *transaction) InsertRegistration(registration domain.Registration) error {
	return t.writeBody(registration, `INSERT INTO contest_registrations (contest_id,user_id,registration_id,body)
		VALUES ($1,$2,$3,$4::jsonb)`, t.contestID, registration.UserID, registration.ID)
}

func (t *transaction) PublishRegistration(publication domain.RegistrationPublication) error {
	if publication.ContestID != t.contestID {
		return application.ErrConflict
	}
	if t.publish == nil {
		return application.ErrUnavailable
	}
	return t.publish(t.ctx, t.tx, publication)
}

func (t *transaction) Reminder(revision int64, userID string) (*domain.Reminder, error) {
	return readBody[domain.Reminder](t, `SELECT body FROM contest_reminders
		WHERE contest_id=$1 AND revision=$2 AND user_id=$3`, t.contestID, revision, userID)
}

func (t *transaction) Slot(reminderID string, channel domain.Channel) (*domain.Slot, error) {
	return readBody[domain.Slot](t, `SELECT s.body FROM contest_reminder_slots s
		JOIN contest_reminders r USING (reminder_id)
		WHERE r.contest_id=$1 AND s.reminder_id=$2 AND s.channel=$3`,
		t.contestID, reminderID, channel)
}

func (t *transaction) SaveSlot(reminderID string, channel domain.Channel, slot domain.Slot) error {
	return t.writeBody(slot, `INSERT INTO contest_reminder_slots (reminder_id,channel,body)
		VALUES ((SELECT reminder_id FROM contest_reminders WHERE contest_id=$1 AND reminder_id=$2),$3,$4::jsonb)
		ON CONFLICT (reminder_id,channel) DO UPDATE SET body=EXCLUDED.body`, t.contestID, reminderID, channel)
}

func (t *transaction) Attempt(attemptID string) (*domain.Attempt, error) {
	row := t.tx.QueryRowContext(t.ctx, `SELECT a.binding, d.body, o.body, a.contest_id=$1::uuid
		FROM contest_reminder_attempts a
		LEFT JOIN LATERAL (SELECT body FROM contest_reminder_decisions
			WHERE attempt_id=a.attempt_id ORDER BY revision DESC LIMIT 1) d ON true
		LEFT JOIN LATERAL (SELECT body FROM contest_reminder_outcomes
			WHERE attempt_id=a.attempt_id ORDER BY revision DESC LIMIT 1) o ON true
		WHERE a.attempt_id=$2`, t.contestID, attemptID)
	var binding, decision, outcome []byte
	var belongs bool
	if err := row.Scan(&binding, &decision, &outcome, &belongs); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if !belongs {
		return nil, application.ErrConflict
	}
	var attempt domain.Attempt
	if err := json.Unmarshal(binding, &attempt.Binding); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(decision, &attempt.Decision); err != nil {
		return nil, err
	}
	if outcome != nil {
		if err := json.Unmarshal(outcome, &attempt.Outcome); err != nil {
			return nil, err
		}
	}
	return &attempt, nil
}

func (t *transaction) AppendDecision(binding domain.Binding, decision domain.Decision) error {
	if binding.ContestID != t.contestID {
		return application.ErrConflict
	}
	raw, err := json.Marshal(binding)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(t.ctx, `INSERT INTO contest_reminder_attempts (attempt_id,contest_id,reminder_id,channel,binding)
		VALUES ($1,$2,$3,$4,$5::jsonb) ON CONFLICT (attempt_id) DO NOTHING`,
		binding.AttemptID, t.contestID, binding.ReminderID, binding.Channel, string(raw))
	if err != nil {
		return err
	}
	var matches bool
	err = t.tx.QueryRowContext(t.ctx, `SELECT contest_id=$1::uuid AND binding=$3::jsonb
		FROM contest_reminder_attempts WHERE attempt_id=$2`, t.contestID, binding.AttemptID, string(raw)).Scan(&matches)
	if err != nil {
		return err
	}
	if !matches {
		return application.ErrConflict
	}
	return t.writeBody(decision, `INSERT INTO contest_reminder_decisions (attempt_id,revision,body) VALUES ($1,$2,$3::jsonb)`,
		binding.AttemptID, decision.Revision)
}

func (t *transaction) AppendOutcome(attemptID string, outcome domain.Outcome) error {
	return t.writeBody(outcome, `INSERT INTO contest_reminder_outcomes (attempt_id,revision,body)
		VALUES ((SELECT attempt_id FROM contest_reminder_attempts WHERE contest_id=$1 AND attempt_id=$2),$3,$4::jsonb)`,
		t.contestID, attemptID, outcome.Revision)
}

func readBody[T any](t *transaction, query string, args ...any) (*T, error) {
	var raw []byte
	err := t.tx.QueryRowContext(t.ctx, query, args...).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var result T
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (t *transaction) writeBody(body any, query string, args ...any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	_, err = t.tx.ExecContext(t.ctx, query, append(args, string(raw))...)
	return err
}
