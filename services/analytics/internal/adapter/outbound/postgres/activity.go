package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"go-judge-system/services/analytics/internal/application/port/outbound"
	"go-judge-system/services/analytics/internal/domain"
	"time"
)

type repository struct{ db *sql.DB }

func New(db *sql.DB) outbound.Repository { return repository{db} }

func (r repository) Apply(ctx context.Context, a domain.Activity) error {
	encoded, err := json.Marshal(a)
	if err != nil {
		return err
	}
	hash := sha256.Sum256(encoded)
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(ctx, `INSERT INTO analytics_receipts(source,event_id,fingerprint) VALUES($1,$2,$3) ON CONFLICT DO NOTHING`, a.Source, a.EventID, hash[:])
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		var old []byte
		if err = tx.QueryRowContext(ctx, `SELECT fingerprint FROM analytics_receipts WHERE source=$1 AND event_id=$2`, a.Source, a.EventID).Scan(&old); err != nil {
			return err
		}
		if !bytes.Equal(old, hash[:]) {
			return domain.ErrConflict
		}
		return nil
	}
	// The same submission cannot move between Contest and practice on replay.
	if a.Kind == "competition" || a.Kind == "practice" {
		if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "submission/"+a.Key); err != nil {
			return err
		}
		var changed bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT FROM analytics_activity WHERE kind IN ('practice','competition') AND identity_key=$1 AND kind<>$2)`, a.Key, a.Kind).Scan(&changed); err != nil {
			return err
		}
		if changed {
			return domain.ErrConflict
		}
	}
	res, err = tx.ExecContext(ctx, `INSERT INTO analytics_activity(kind,identity_key,account_id,at_utc,track)
 VALUES($1,$2,$3,$4,$5) ON CONFLICT DO NOTHING`, a.Kind, a.Key, a.Account, a.At, a.Track)
	if err != nil {
		return err
	}
	n, err = res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		var same bool
		err = tx.QueryRowContext(ctx, `SELECT account_id=$3 AND at_utc=$4 AND track=$5 FROM analytics_activity
   WHERE kind=$1 AND identity_key=$2`, a.Kind, a.Key, a.Account, a.At, a.Track).Scan(&same)
		if err != nil {
			return err
		}
		if !same {
			return domain.ErrConflict
		}
	}
	return tx.Commit()
}

// All three resolutions share one PostgreSQL snapshot. No sum of DAU is used for MAU.
func (r repository) Read(ctx context.Context, w domain.Interval) (domain.Report, error) {
	rows, err := r.db.QueryContext(ctx, `WITH activity AS (
 SELECT account_id,kind,track,at_utc AT TIME ZONE 'UTC' AS at
 FROM analytics_activity WHERE at_utc >= $1 AND at_utc < $2 AND kind NOT IN ('signup','verified')
 ), buckets AS (
 SELECT *,at::date AS day,date_trunc('week',at)::date AS week FROM activity
 )
 SELECT grouping(day,week),coalesce(day,week,$3::date),count(distinct account_id),
 count(*) filter(where kind in ('practice','quiz') and track='dsa'),
 count(*) filter(where kind in ('practice','quiz') and track='beyond-leetcode'),
 count(distinct account_id) filter(where kind='registration')
 FROM buckets GROUP BY GROUPING SETS ((day),(week),()) ORDER BY 1,2`, w.Start, w.End, w.Start.Format(time.DateOnly))
	if err != nil {
		return domain.Report{}, err
	}
	defer rows.Close()
	result := domain.Report{Interval: w, Coverage: "retained_events", Days: []domain.Period{}, Weeks: []domain.Period{}}
	for rows.Next() {
		var p domain.Period
		var g int
		var day time.Time
		if err = rows.Scan(&g, &day, &p.Active, &p.DSA, &p.Beyond, &p.Registrants); err != nil {
			return domain.Report{}, err
		}
		p.From = day.Format(time.DateOnly)
		switch g {
		case 1:
			result.Days = append(result.Days, p)
		case 2:
			result.Weeks = append(result.Weeks, p)
		case 3:
			result.Monthly = p.Active
		}
	}
	if err = rows.Err(); err != nil {
		return domain.Report{}, err
	}
	return result, nil
}
