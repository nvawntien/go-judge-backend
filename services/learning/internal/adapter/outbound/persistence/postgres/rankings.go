package postgres

import (
	"context"
	"database/sql"

	"go-judge-system/pkg/rankings"
)

type Scores struct{ DB *sql.DB }

func (s Scores) Scores(ctx context.Context, metric rankings.Metric) ([]rankings.Score, error) {
	var query string
	switch metric {
	case rankings.XP:
		query = `SELECT w.user_id::text,sum(r.points) FROM learning_first_awards w
 JOIN learning_activity_receipts r USING(user_id,kind,item_id,owner,event_id)
 GROUP BY w.user_id HAVING sum(r.points)>0 LIMIT $1`
	case rankings.Solved:
		query = `SELECT user_id::text,count(DISTINCT item_id) FROM learning_first_awards
 WHERE kind='problem' GROUP BY user_id LIMIT $1`
	default:
		return nil, rankings.ErrUnavailable
	}
	rows, err := s.DB.QueryContext(ctx, query, rankings.MaxCandidates+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []rankings.Score
	for rows.Next() {
		var score rankings.Score
		if err := rows.Scan(&score.ID, &score.Value); err != nil {
			return nil, err
		}
		out = append(out, score)
	}
	return out, rows.Err()
}
