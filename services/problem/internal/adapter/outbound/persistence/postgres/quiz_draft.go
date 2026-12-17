package postgres

import (
	"context"
	"database/sql"
	"errors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type QuizDraftStore struct{ primary *sql.DB }

var _ outbound.QuizDraftStore = (*QuizDraftStore)(nil)

func NewQuizDraftStore(primary *sql.DB) (*QuizDraftStore, error) {
	if primary == nil {
		return nil, reviewlifecycle.ErrInvalid
	}
	return &QuizDraftStore{primary}, nil
}
func draftUUID(s string) bool {
	id, e := uuid.Parse(s)
	return e == nil && id != uuid.Nil && id.String() == s
}

// SaveAuthorized follows author -> content -> Quiz lock ordering. All immutable payload and
// draft pointer writes share this transaction. No external observations occur here.
func (s *QuizDraftStore) SaveAuthorized(ctx context.Context, author, quiz, expected string, r reviewlifecycle.QuizRevision, authorize func() error) error {
	if authorize == nil {
		return reviewlifecycle.ErrInvalid
	}
	ctx, cancel := context.WithTimeout(ctx, reviewUnitBudget)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s == nil || s.primary == nil || !draftUUID(author) || !draftUUID(quiz) || r.Validate() != nil || (expected != "" && !draftUUID(expected)) || (expected == "" && r.Number() != 1) {
		return reviewlifecycle.ErrInvalid
	}
	tx, err := s.primary.BeginTx(ctx, nil)
	if err != nil {
		return reviewUnitError(ctx, err)
	}
	defer tx.Rollback()
	fail := func(e error) error {
		if e == nil {
			return nil
		}
		return reviewUnitError(ctx, e)
	}
	if _, err = tx.ExecContext(ctx, reviewAuthorInsert, author); err != nil {
		return fail(err)
	}
	var locked string
	if err = tx.QueryRowContext(ctx, reviewAuthorLock, author).Scan(&locked); err != nil {
		return fail(err)
	}
	var owner, qid, track string
	var current sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT author_id::text,quiz_id::text,track,draft_revision_id::text FROM public.review_contents WHERE id=$1 AND kind='quiz' FOR UPDATE`, r.ContentID()).Scan(&owner, &qid, &track, &current)
	if err == nil || errors.Is(err, sql.ErrNoRows) {
		if denied := authorize(); denied != nil {
			return denied
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		if expected != "" {
			return reviewlifecycle.ErrConflict
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO public.quizzes(id,author_id,track) VALUES($1,$2,$3)`, quiz, author, r.Track()); err != nil {
			var pgerr *pgconn.PgError
			if errors.As(err, &pgerr) && pgerr.Code == "23505" {
				return reviewlifecycle.ErrConflict
			}
			return fail(err)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO public.review_contents(id,kind,quiz_id,author_id,track) VALUES($1,'quiz',$2,$3,$4)`, r.ContentID(), quiz, author, r.Track()); err != nil {
			return fail(err)
		}
	} else {
		if err != nil {
			return fail(err)
		}
		if owner != author || qid != quiz || track != string(r.Track()) {
			return reviewlifecycle.ErrConflict
		}
	}
	var visible bool
	if err = tx.QueryRowContext(ctx, `SELECT track=$3 AND deleted_at IS NULL AND NOT is_hidden FROM public.quizzes WHERE id=$1 AND author_id=$2 FOR UPDATE`, quiz, author, r.Track()).Scan(&visible); err != nil {
		return fail(err)
	}
	if denied := authorize(); denied != nil {
		return denied
	}
	if !visible {
		return reviewlifecycle.ErrConflict
	}
	// Replay is accepted only for the identical current immutable payload.
	if current.Valid && current.String == r.ID() {
		if r.Number() == 1 {
			if expected != "" {
				return reviewlifecycle.ErrConflict
			}
		} else {
			var prior bool
			if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM public.content_revisions WHERE id=$1 AND content_id=$2 AND revision_number=$3-1)`, expected, r.ContentID(), r.Number()).Scan(&prior); err != nil {
				return fail(err)
			}
			if !prior {
				return reviewlifecycle.ErrConflict
			}
		}
		var same bool
		opts := r.Options()
		err = tx.QueryRowContext(ctx, `SELECT c.revision_number=$2 AND q.validator_revision='quiz-v1' AND q.question=$3 AND q.options=ARRAY[$4,$5,$6,$7]::text[] AND q.correct_option=$8 AND q.explanation=$9 FROM public.content_revisions c JOIN public.quiz_revisions q ON q.revision_id=c.id WHERE c.id=$1`, r.ID(), r.Number(), r.Question(), opts[0], opts[1], opts[2], opts[3], r.CorrectOption(), r.Explanation()).Scan(&same)
		if err != nil {
			return fail(err)
		}
		if !same {
			return reviewlifecycle.ErrConflict
		}
		return fail(tx.Commit())
	}
	if current.String != expected || (expected != "" && !current.Valid) {
		return reviewlifecycle.ErrConflict
	}
	if current.Valid {
		var next bool
		if err = tx.QueryRowContext(ctx, `SELECT revision_number < 9223372036854775807 AND revision_number=$2-1 FROM public.content_revisions WHERE id=$1 AND content_id=$3`, expected, r.Number(), r.ContentID()).Scan(&next); err != nil {
			return fail(err)
		}
		if !next {
			return reviewlifecycle.ErrConflict
		}
	}
	var busy bool
	if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM public.content_reviews WHERE content_id=$1 AND state IN ('precheck','pending','claimed'))`, r.ContentID()).Scan(&busy); err != nil {
		return fail(err)
	}
	if busy {
		return reviewlifecycle.ErrConflict
	}
	w, _ := NewQuizRevisionWriter(tx)
	if err = w.Save(ctx, r); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `UPDATE public.review_contents SET draft_revision_id=$2 WHERE id=$1`, r.ContentID(), r.ID()); err != nil {
		return fail(err)
	}
	return fail(tx.Commit())
}
