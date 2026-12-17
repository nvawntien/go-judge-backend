package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

type ReminderPublisher func(context.Context, *sql.Tx, domain.ReminderPublication) error

// NewWithPublications is a dormant composition seam. Both callbacks receive the
// identical owning SQL transaction; neither may commit or publish to Kafka.
func NewWithPublications(db *sql.DB, registration RegistrationPublisher, reminder ReminderPublisher) *Store {
	return &Store{db: db, publishRegistration: registration, publishReminder: reminder}
}

var _ application.SchedulingTx = (*transaction)(nil)

func (t *transaction) Registrations(afterUserID string, limit int) ([]domain.Registration, error) {
	if limit < 1 || limit > application.MaxReminderPage+1 ||
		(afterUserID != "" && !domain.IsCanonicalUUID(afterUserID)) {
		return nil, application.ErrInvalid
	}
	rows, err := t.tx.QueryContext(t.ctx, `SELECT body FROM contest_registrations
		WHERE contest_id=$1 AND ($2::text='' OR user_id>NULLIF($2::text,'')::uuid)
		ORDER BY user_id LIMIT $3`, t.contestID, afterUserID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var result []domain.Registration
	for rows.Next() {
		var body []byte
		var registration domain.Registration
		if err := rows.Scan(&body); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(body, &registration); err != nil {
			return nil, err
		}
		result = append(result, registration)
	}
	return result, rows.Err()
}

func (t *transaction) ScheduledReminder(revision int64, userID string) (*domain.ReminderPublication, error) {
	var raw, rawReminder []byte
	var reminderID, factID, publicationID string
	err := t.tx.QueryRowContext(t.ctx, `SELECT p.body,r.body,r.reminder_id,r.fact_id,p.publication_id FROM contest_reminder_publications p
		JOIN contest_reminders r USING(reminder_id)
		WHERE r.contest_id=$1 AND r.revision=$2 AND r.user_id=$3`, t.contestID, revision, userID).
		Scan(&raw, &rawReminder, &reminderID, &factID, &publicationID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var p domain.ReminderPublication
	var reminder domain.Reminder
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(rawReminder, &reminder); err != nil {
		return nil, err
	}
	if p.Reminder != reminder || reminder.ID != reminderID || reminder.FactID != factID ||
		p.PublicationID != publicationID || reminder.ContestID != t.contestID || reminder.Revision != revision || reminder.UserID != userID {
		return nil, application.ErrConflict
	}
	return &p, nil
}

func (t *transaction) InsertScheduledReminder(p domain.ReminderPublication) error {
	r := p.Reminder
	if r.ContestID != t.contestID {
		return application.ErrConflict
	}
	body, err := json.Marshal(r)
	if err != nil {
		return err
	}
	// The held Contest anchor also serializes missing reminder keys. Uniqueness
	// remains the final database guard; a conflict rolls back every business row.
	if _, err := t.tx.ExecContext(t.ctx, `INSERT INTO contest_reminders
		(contest_id,revision,user_id,reminder_id,fact_id,body) VALUES($1,$2,$3,$4,$5,$6::jsonb)`,
		r.ContestID, r.Revision, r.UserID, r.ID, r.FactID, string(body)); err != nil {
		return err
	}
	return t.writeBody(p, `INSERT INTO contest_reminder_publications
		(reminder_id,publication_id,body) VALUES($1,$2,$3::jsonb)`, r.ID, p.PublicationID)
}

func (t *transaction) PublishReminder(ctx context.Context, p domain.ReminderPublication) error {
	if p.Reminder.ContestID != t.contestID {
		return application.ErrConflict
	}
	if t.publishReminder == nil {
		return application.ErrUnavailable
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return t.publishReminder(ctx, t.tx, p)
}

func (s *Store) DueReminders(ctx context.Context, after application.ReminderCandidate) ([]application.ReminderCandidate, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT c.id::text,g.user_id::text,c.current_revision
 FROM contests c JOIN contest_schedules s ON (s.contest_id,s.revision)=(c.id,c.current_revision)
 JOIN contest_registrations g ON g.contest_id=c.id
 WHERE (s.body->>'StartsAt')::timestamptz > statement_timestamp()
 AND (s.body->>'StartsAt')::timestamptz <= statement_timestamp()+interval '30 minutes'
 AND ($1::text='' OR (c.id,g.user_id)>(NULLIF($1::text,'')::uuid,NULLIF($2::text,'')::uuid))
 AND NOT EXISTS(SELECT 1 FROM contest_reminders r WHERE (r.contest_id,r.revision,r.user_id)=(c.id,c.current_revision,g.user_id))
 ORDER BY c.id,g.user_id LIMIT $3`, after.ContestID, after.UserID, application.MaxReminderPage)
	if err != nil {
		return nil, application.ErrUnavailable
	}
	defer rows.Close()
	var batch []application.ReminderCandidate
	for rows.Next() {
		var hint application.ReminderCandidate
		if err := rows.Scan(&hint.ContestID, &hint.UserID, &hint.Revision); err != nil {
			return nil, application.ErrUnavailable
		}
		batch = append(batch, hint)
	}
	if rows.Err() != nil {
		return nil, application.ErrUnavailable
	}
	return batch, nil
}
