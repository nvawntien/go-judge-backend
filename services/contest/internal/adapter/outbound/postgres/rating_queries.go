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

var _ application.RatingReadStore = (*Store)(nil)

func (s *Store) UserRating(ctx context.Context, user string) (*domain.UserRating, error) {
	v := domain.UserRating{UserID: user, Rating: domain.InitialRating}
	err := s.db.QueryRowContext(ctx, `SELECT rating,revision,updated_at FROM contest_user_ratings WHERE user_id=$1`, user).Scan(&v.Rating, &v.Revision, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return &v, nil
	} // Auth visibility already established the real user.
	if err != nil {
		return nil, application.ErrUnavailable
	}
	return &v, nil
}
func (s *Store) UserRatingHistory(ctx context.Context, user string, limit, offset int) ([]application.RatingHistory, int64, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, 0, application.ErrUnavailable
	}
	defer tx.Rollback()
	var total int64
	if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM contest_rating_history WHERE user_id=$1`, user).Scan(&total); err != nil {
		return nil, 0, application.ErrUnavailable
	}
	rows, err := tx.QueryContext(ctx, `SELECT h.body,a.body FROM contest_rating_history h JOIN contest_rating_applications a ON a.contest_id=h.contest_id WHERE h.user_id=$1 ORDER BY h.user_revision DESC LIMIT $2 OFFSET $3`, user, limit, offset)
	if err != nil {
		return nil, 0, application.ErrUnavailable
	}
	result := []application.RatingHistory{}
	for rows.Next() {
		var h, a []byte
		if err := rows.Scan(&h, &a); err != nil {
			rows.Close()
			return nil, 0, application.ErrUnavailable
		}
		var change domain.RatingChange
		var app domain.RatingApplication
		if json.Unmarshal(h, &change) != nil || json.Unmarshal(a, &app) != nil {
			rows.Close()
			return nil, 0, application.ErrUnavailable
		}
		result = append(result, application.RatingHistory{ContestID: app.ContestID, ApplicationID: app.ID, RatingInputID: app.RatingInputID, StandingsRevision: app.StandingsRevision, Algorithm: app.Algorithm, AppliedAt: app.AppliedAt.UTC().Format(time.RFC3339Nano), Change: change})
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, 0, application.ErrUnavailable
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, application.ErrUnavailable
	}
	return result, total, nil
}
func (s *Store) ContestRatings(ctx context.Context, id string) (*domain.RatingApplication, error) {
	var result *domain.RatingApplication
	err := s.Transact(ctx, id, func(base application.Tx) error {
		contest, err := base.Contest()
		if err != nil {
			return err
		}
		if contest == nil || contest.CurrentRevision == 0 {
			return application.ErrNotFound
		}
		result, err = base.(application.RatingTx).RatingApplication()
		return err
	})
	return result, err
}
func (s *Store) DueRatings(ctx context.Context, after application.RatingCursor, limit int) ([]application.RatingCursor, error) {
	if limit < 1 || limit > 100 || (after.FinalizedAt.IsZero() && after.ContestID != "") || (!after.FinalizedAt.IsZero() && !domain.IsCanonicalUUID(after.ContestID)) {
		return nil, application.ErrInvalid
	}
	var afterTime, afterID any
	if !after.FinalizedAt.IsZero() {
		afterTime = after.FinalizedAt.UTC()
		afterID = after.ContestID
	}
	rows, err := s.db.QueryContext(ctx, `SELECT r.contest_id::text,(r.body->>'FinalizedAt')::timestamptz AS finalized_at
 FROM contest_result_states r LEFT JOIN contest_rating_applications a ON a.contest_id=r.contest_id
 WHERE r.finalized AND a.contest_id IS NULL AND
 ($1::timestamptz IS NULL OR ((r.body->>'FinalizedAt')::timestamptz,r.contest_id)>($1::timestamptz,$2::uuid))
 ORDER BY finalized_at,r.contest_id LIMIT $3`, afterTime, afterID, limit)
	if err != nil {
		return nil, application.ErrUnavailable
	}
	defer rows.Close()
	result := []application.RatingCursor{}
	for rows.Next() {
		var cursor application.RatingCursor
		if err := rows.Scan(&cursor.ContestID, &cursor.FinalizedAt); err != nil {
			return nil, application.ErrUnavailable
		}
		cursor.FinalizedAt = cursor.FinalizedAt.UTC()
		result = append(result, cursor)
	}
	if rows.Err() != nil {
		return nil, application.ErrUnavailable
	}
	return result, nil
}
