package postgres

import (
	"context"
	"database/sql"
	"github.com/google/uuid"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
	"time"
)

func NewProfileSnapshot(db *sql.DB) outbound.ProfileSnapshot { return &activityLedger{db} }

// One snapshot, with no open transaction during the remote catalog lookup.
const profileQuery = `
WITH solved AS (
 SELECT r.item_id::bigint id,r.difficulty FROM learning_first_awards w
 JOIN learning_activity_receipts r USING(user_id,kind,item_id,owner,event_id)
 WHERE w.user_id=$1 AND w.kind='problem' LIMIT 10001
), daily(d,problems,quizzes,contests) AS (
 SELECT (occurred_at AT TIME ZONE 'UTC')::date d,
 count(DISTINCT item_id) FILTER(WHERE kind='problem'),
 count(DISTINCT item_id) FILTER(WHERE kind='quiz'),
 count(DISTINCT item_id) FILTER(WHERE kind='participation')
 FROM learning_activity_receipts
 WHERE user_id=$1 AND occurred_at>=$2 AND occurred_at<$3 GROUP BY 1
)
SELECT id,difficulty,'' AS day,0,0,0 FROM solved
UNION ALL SELECT 0,'',to_char(d,'YYYY-MM-DD'),problems,quizzes,contests
 FROM daily
ORDER BY 3,1`

func (l *activityLedger) ReadSnapshot(ctx context.Context, id uuid.UUID, now time.Time) (domain.ProfileActivity, []int64, error) {
	var empty, out domain.ProfileActivity
	tomorrow := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, 1)
	rows, err := l.db.QueryContext(ctx, profileQuery, id, tomorrow.AddDate(0, 0, -365), tomorrow)
	if err != nil {
		return empty, nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var problem int64
		var grade string
		var day domain.ProfileDay
		if err = rows.Scan(&problem, &grade, &day.Date, &day.Problems, &day.Quizzes, &day.Contests); err != nil {
			return empty, nil, err
		}
		if day.Date != "" {
			out.Days = append(out.Days, day)
			continue
		}
		if problem <= 0 || len(ids) >= 10000 {
			return empty, nil, domain.ErrActivity
		}
		ids = append(ids, problem)
		switch grade {
		case "easy":
			out.Easy++
		case "medium":
			out.Medium++
		case "hard":
			out.Hard++
		default:
			return empty, nil, domain.ErrActivity
		}
	}
	if err = rows.Err(); err != nil {
		return empty, nil, err
	}
	return out, ids, nil
}
