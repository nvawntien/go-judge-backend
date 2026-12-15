package postgres

import (
	"context"
	"database/sql"
	"errors"

	"go-judge-system/services/problem/internal/application/usecase/quiz"
)

type reservationGrades struct{ db *sql.DB }

func NewReservationGrades(db *sql.DB) quiz.ReservationGrades { return reservationGrades{db} }

func (r reservationGrades) ReservedDifficulty(ctx context.Context, contestID string, id int64) (string, error) {
	var difficulty string
	err := r.db.QueryRowContext(ctx, `SELECT p.difficulty FROM public.problem_contest_reservation_claims c
 JOIN public.problems p ON p.id=c.problem_id
 WHERE c.contest_id=$1 AND c.problem_id=$2 AND p.track='dsa' AND p.deleted_at IS NULL`, contestID, id).Scan(&difficulty)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return difficulty, err
}
