package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

const viewColumns = `c.id::text,c.body,m.body,s.body,COALESCE(r.body,'{}'::jsonb),clock_timestamp()`
const viewFrom = ` FROM contests c JOIN contest_metadata m ON m.contest_id=c.id
 LEFT JOIN contest_schedules s ON s.contest_id=c.id AND s.revision=c.current_revision
 LEFT JOIN contest_result_states r ON r.contest_id=c.id `

var _ application.ReadStore = (*Store)(nil)

func (s *Store) List(ctx context.Context, page, size int) ([]application.ContestView, int64, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, 0, application.ErrUnavailable
	}
	defer tx.Rollback()
	var total int64
	if err := tx.QueryRowContext(ctx, `SELECT count(*)`+viewFrom+`WHERE c.current_revision IS NOT NULL`).Scan(&total); err != nil {
		return nil, 0, application.ErrUnavailable
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+viewColumns+viewFrom+`WHERE c.current_revision IS NOT NULL ORDER BY (s.body->>'StartsAt')::timestamptz DESC,c.id LIMIT $1 OFFSET $2`, size, (page-1)*size)
	if err != nil {
		return nil, 0, application.ErrUnavailable
	}
	defer rows.Close()
	result := []application.ContestView{}
	for rows.Next() {
		v, err := scanView(rows)
		if err != nil {
			return nil, 0, application.ErrUnavailable
		}
		result = append(result, v)
	}
	if rows.Err() != nil {
		return nil, 0, application.ErrUnavailable
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, application.ErrUnavailable
	}
	return result, total, nil
}

func (s *Store) ListAdmin(ctx context.Context, page, size int) ([]application.ContestView, int64, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, 0, application.ErrUnavailable
	}
	defer tx.Rollback()
	var total int64
	if err := tx.QueryRowContext(ctx, `SELECT count(*)`+viewFrom).Scan(&total); err != nil {
		return nil, 0, application.ErrUnavailable
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+viewColumns+viewFrom+`ORDER BY COALESCE((s.body->>'StartsAt')::timestamptz,(m.body->'Draft'->>'StartsAt')::timestamptz) DESC,c.id LIMIT $1 OFFSET $2`, size, (page-1)*size)
	if err != nil {
		return nil, 0, application.ErrUnavailable
	}
	defer rows.Close()
	result := []application.ContestView{}
	for rows.Next() {
		v, err := scanView(rows)
		if err != nil {
			return nil, 0, application.ErrUnavailable
		}
		result = append(result, v)
	}
	if rows.Err() != nil {
		return nil, 0, application.ErrUnavailable
	}
	if err := tx.Commit(); err != nil {
		return nil, 0, application.ErrUnavailable
	}
	return result, total, nil
}

func (s *Store) Detail(ctx context.Context, id string, admin bool) (application.ContestView, error) {
	v, err := scanView(s.db.QueryRowContext(ctx, `SELECT `+viewColumns+viewFrom+`WHERE c.id=$1 AND ($2 OR c.current_revision IS NOT NULL)`, id, admin))
	if errors.Is(err, sql.ErrNoRows) {
		return application.ContestView{}, application.ErrNotFound
	}
	if err != nil {
		return application.ContestView{}, application.ErrUnavailable
	}
	return v, nil
}

func scanView(row interface{ Scan(...any) error }) (application.ContestView, error) {
	var v application.ContestView
	var contest, metadata, schedule, state []byte
	if err := row.Scan(&v.ID, &contest, &metadata, &schedule, &state, &v.Now); err != nil {
		return v, err
	}
	var anchor domain.Contest
	if err := json.Unmarshal(contest, &anchor); err != nil {
		return v, err
	}
	v.Pending = anchor.Pending != nil
	if err := json.Unmarshal(metadata, &v.Metadata); err != nil {
		return v, err
	}
	v.Schedule = v.Metadata.Draft
	v.Confirmed = schedule != nil
	if v.Confirmed {
		if err := json.Unmarshal(schedule, &v.Schedule); err != nil {
			return v, err
		}
	}
	if err := json.Unmarshal(state, &v.Results); err != nil {
		return v, err
	}
	return v, nil
}

func (s *Store) DueFinalizations(ctx context.Context, limit int) ([]string, error) {
	if limit < 1 || limit > 100 {
		return nil, application.ErrInvalid
	}
	rows, err := s.db.QueryContext(ctx, `SELECT c.id::text`+viewFrom+`WHERE c.current_revision IS NOT NULL AND (s.body->>'EndsAt')::timestamptz<=clock_timestamp() AND NOT COALESCE(r.finalized,false) ORDER BY (s.body->>'EndsAt')::timestamptz,c.id LIMIT $1`, limit)
	if err != nil {
		return nil, application.ErrUnavailable
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, application.ErrUnavailable
		}
		ids = append(ids, id)
	}
	if rows.Err() != nil {
		return nil, application.ErrUnavailable
	}
	return ids, nil
}
