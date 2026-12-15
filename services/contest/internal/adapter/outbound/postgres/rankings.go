package postgres

import (
	"context"

	"go-judge-system/pkg/rankings"
)

// Only applied ratings qualify. Do not include unrated baseline rows.
func (s *Store) Scores(ctx context.Context, metric rankings.Metric) ([]rankings.Score, error) {
	if metric != rankings.ELO {
		return nil, rankings.ErrUnavailable
	}
	rows, err := s.db.QueryContext(ctx, "SELECT user_id::text,rating FROM contest_user_ratings WHERE revision>0 LIMIT $1", rankings.MaxCandidates+1)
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
