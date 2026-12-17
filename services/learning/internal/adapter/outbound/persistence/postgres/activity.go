package postgres

import (
	"context"
	"database/sql"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

type activityLedger struct{ db *sql.DB }

func NewActivityLedger(db *sql.DB) outbound.ActivityLedger { return &activityLedger{db} }

func (l *activityLedger) RecordActivity(ctx context.Context, a domain.Activity, participation ...domain.Activity) error {
	if len(participation) > 1 {
		return domain.ErrActivity
	}
	if len(participation) == 1 {
		p := participation[0]
		if p.Kind != domain.Participation || a.Kind != domain.Problem || p.UserID != a.UserID || p.EventID != a.EventID || p.Digest != a.Digest || p.At.After(a.At) {
			return domain.ErrActivity
		}
	}
	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Serialize first-award selection for this learner even when no award exists.
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 71))`, a.UserID.String()); err != nil {
		return err
	}
	if err = insertActivity(ctx, tx, a); err != nil {
		return err
	}
	if len(participation) == 1 {
		if err = insertActivity(ctx, tx, participation[0]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func insertActivity(ctx context.Context, tx *sql.Tx, a domain.Activity) error {
	points, err := a.Points()
	if err != nil {
		return err
	}
	args := []any{a.Owner, a.EventID, a.Digest[:], a.UserID, a.Kind, a.ItemID, a.At.UTC(), a.Difficulty, points}
	inserted, err := tx.ExecContext(ctx, `INSERT INTO learning_activity_receipts
 (owner,event_id,payload_sha256,user_id,kind,item_id,occurred_at,difficulty,points)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT (owner,event_id) DO NOTHING`, args...)
	if err != nil {
		return err
	}
	count, err := inserted.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		var same bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM learning_activity_receipts WHERE
 (owner,event_id,payload_sha256,user_id,kind,item_id,occurred_at,difficulty,points)=($1,$2,$3,$4,$5,$6,$7,$8,$9))`, args...).Scan(&same)
		if err != nil {
			return err
		}
		if !same {
			return domain.ErrConflict
		}
		return nil
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO learning_active_days(user_id,active_on) VALUES ($1,($2::timestamptz AT TIME ZONE 'UTC')::date) ON CONFLICT DO NOTHING`, a.UserID, a.At); err != nil {
		return err
	}
	if points > 0 {
		_, err = tx.ExecContext(ctx, `INSERT INTO learning_first_awards AS original(user_id,kind,item_id,owner,event_id)
 VALUES ($1,$2,$3,$4,$5) ON CONFLICT(user_id,kind,item_id) DO UPDATE
 SET event_id=excluded.event_id,owner=excluded.owner WHERE
 ($6::timestamptz,excluded.event_id)<(SELECT occurred_at,event_id FROM learning_activity_receipts r
 WHERE r.owner=original.owner AND r.event_id=original.event_id)`, a.UserID, a.Kind, a.ItemID, a.Owner, a.EventID, a.At)
		if err != nil {
			return err
		}
	}
	return nil
}

func (l *activityLedger) Achievements(ctx context.Context, user uuid.UUID, now time.Time) (domain.Achievements, error) {
	if user == uuid.Nil {
		return domain.Achievements{}, domain.ErrActivity
	}
	// One PostgreSQL snapshot keeps the score and day series consistent.
	rows, err := l.db.QueryContext(ctx, `SELECT score.xp, d.active_on FROM
 (SELECT coalesce(sum(r.points),0) AS xp FROM learning_first_awards w JOIN learning_activity_receipts r USING(owner,event_id)
 WHERE w.user_id=$1) score LEFT JOIN learning_active_days d ON d.user_id=$1 ORDER BY d.active_on`, user)
	if err != nil {
		return domain.Achievements{}, err
	}
	defer rows.Close()
	var xp int64
	var days []time.Time
	for rows.Next() {
		var day sql.NullTime
		if err = rows.Scan(&xp, &day); err != nil {
			return domain.Achievements{}, err
		}
		if day.Valid {
			days = append(days, day.Time)
		}
	}
	if err = rows.Err(); err != nil {
		return domain.Achievements{}, err
	}
	return domain.Summarize(xp, days, now)
}

// RecordedActivity checks the immutable owner identity before looking up mutable
// catalog metadata. A replay never replaces the original classification.
func (l *activityLedger) RecordedActivity(ctx context.Context, a domain.Activity) (bool, error) {
	var same bool
	err := l.db.QueryRowContext(ctx, `SELECT (payload_sha256,user_id,kind,item_id,occurred_at)=($3,$4,$5,$6,$7)
 FROM learning_activity_receipts WHERE owner=$1 AND event_id=$2`, a.Owner, a.EventID, a.Digest[:], a.UserID, a.Kind, a.ItemID, a.At).Scan(&same)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !same {
		return false, domain.ErrConflict
	}
	return true, nil
}
