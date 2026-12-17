package postgres

import (
	"context"
	"database/sql"
	"errors"

	"go-judge-system/services/problem/internal/application/usecase/quiz"
)

// Only the private catalog uses this reader. Grading never changes answer evaluation.
type gradedQuizReader struct{ source *QuizEvaluation }

func NewGradedQuizReader(source *QuizEvaluation) quiz.Reader { return gradedQuizReader{source} }

const quizGradeSQL = "SELECT difficulty FROM public.quiz_difficulties WHERE quiz_id=$1"

func (r gradedQuizReader) Current(ctx context.Context, id string) (quiz.Snapshot, error) {
	s, err := r.source.Current(ctx, id)
	if err != nil {
		return quiz.Snapshot{}, err
	}
	err = r.source.primary.QueryRowContext(ctx, quizGradeSQL, id).Scan(&s.Difficulty)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return quiz.Snapshot{}, quizStorageError(ctx, err)
	}
	return s, nil
}
