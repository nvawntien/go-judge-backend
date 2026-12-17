package postgres

import (
	"context"
	"database/sql"

	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// QuizRevisionWriter is dormant and requires the separately accepted immutable
// schema and an existing same-content Quiz anchor. The caller owns author/track
// authorization, locking and the transaction, including rollback on any error.
// This adapter never starts/commits a transaction or installs schema.
type QuizRevisionWriter struct{ tx *sql.Tx }

var _ outbound.QuizRevisionWriter = (*QuizRevisionWriter)(nil)

func NewQuizRevisionWriter(tx *sql.Tx) (*QuizRevisionWriter, error) {
	if tx == nil {
		return nil, reviewlifecycle.ErrInvalid
	}
	return &QuizRevisionWriter{tx: tx}, nil
}

const insertQuizContentRevision = `INSERT INTO public.content_revisions
 (id, content_id, kind, revision_number) VALUES ($1,$2,'quiz',$3)`
const insertQuizPayload = `INSERT INTO public.quiz_revisions
 (revision_id, kind, validator_revision, question, options, correct_option, explanation)
 VALUES ($1,'quiz',$2,$3,ARRAY[$4,$5,$6,$7]::text[],$8,$9)`

func (w *QuizRevisionWriter) Save(ctx context.Context, r reviewlifecycle.QuizRevision) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if w == nil || w.tx == nil || r.Validate() != nil {
		return reviewlifecycle.ErrInvalid
	}
	if _, err := w.tx.ExecContext(ctx, insertQuizContentRevision, r.ID(), r.ContentID(), r.Number()); err != nil {
		return quizRevisionStorageError(ctx)
	}
	options := r.Options()
	if _, err := w.tx.ExecContext(ctx, insertQuizPayload, r.ID(), reviewlifecycle.QuizValidatorRevision, r.Question(), options[0], options[1], options[2], options[3], r.CorrectOption(), r.Explanation()); err != nil {
		return quizRevisionStorageError(ctx)
	}
	return ctx.Err()
}

func quizRevisionStorageError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return reviewlifecycle.ErrUnavailable // Do not leak private text/driver diagnostics.
}
