package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	shared "go-judge-system/pkg/outbox"
	outboxstore "go-judge-system/pkg/outbox/postgres"
	quiz "go-judge-system/services/problem/internal/application/usecase/quiz"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// QuizEvaluation is dormant owning-primary persistence. The candidate schema
// must be installed by its owner; this constructor runs no DDL or registration.
type QuizEvaluation struct {
	capture  bool
	primary  *sql.DB
	registry *shared.Registry
	store    *outboxstore.Store
}

var _ quiz.Reader = (*QuizEvaluation)(nil)
var _ quiz.Attempts = (*QuizEvaluation)(nil)

func NewQuizEvaluation(primary *sql.DB) (*QuizEvaluation, error) {
	r, err := QuizEvaluationRegistry()
	if err != nil {
		return nil, quiz.ErrUnavailable
	}
	s, err := outboxstore.New(primary, r)
	if err != nil {
		return nil, quiz.ErrUnavailable
	}
	return &QuizEvaluation{primary: primary, registry: r, store: s}, nil
}

func quizUUID(s string) bool {
	u, e := uuid.Parse(s)
	return e == nil && u != uuid.Nil && u.String() == s
}

func quizStorageError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return quiz.ErrUnavailable
	}
	if err == nil {
		return nil
	}
	for _, known := range []error{quiz.ErrInvalid, quiz.ErrConflict, quiz.ErrNotFound} {
		if errors.Is(err, known) {
			return known
		}
	}
	return quiz.ErrUnavailable
}

type quizSQLReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}
type quizRow interface{ Scan(...any) error }

// Never normalize corrupt stored revisions into valid values. The constructor
// validates limits/Unicode/duplicates; the equality checks enforce canonical bytes.
func scanQuizRevision(row quizRow, prefix ...any) (reviewlifecycle.QuizRevision, error) {
	var track contenttrack.Track
	return scanClassifiedRevision(row, &track, append(prefix, &track)...)
}

func scanClassifiedRevision(row quizRow, track *contenttrack.Track, prefix ...any) (reviewlifecycle.QuizRevision, error) {
	var id, content, validator, question, explanation string
	var number int64
	var correct int
	var raw []byte
	dest := append(prefix, &id, &content, &number, &validator, &question, &raw, &correct, &explanation)
	if err := row.Scan(dest...); err != nil {
		return reviewlifecycle.QuizRevision{}, err
	}
	var options []string
	if json.Unmarshal(raw, &options) != nil || validator != reviewlifecycle.QuizValidatorRevision {
		return reviewlifecycle.QuizRevision{}, quiz.ErrUnavailable
	}
	r, err := reviewlifecycle.NewQuizRevision(id, content, number, string(*track), question, options, correct, explanation)
	if err != nil || r.Question() != question || r.Explanation() != explanation {
		return reviewlifecycle.QuizRevision{}, quiz.ErrUnavailable
	}
	canonical := r.Options()
	for i, option := range options {
		if canonical[i] != option {
			return reviewlifecycle.QuizRevision{}, quiz.ErrUnavailable
		}
	}
	return r, nil
}

const quizRevisionColumns = `r.id::text,r.content_id::text,r.revision_number,v.validator_revision,v.question,to_json(v.options),v.correct_option,v.explanation`
const quizCurrentSQL = `SELECT q.id::text,c.id::text,c.track,` + quizRevisionColumns + `
 FROM public.quizzes q JOIN public.review_contents c ON c.quiz_id=q.id AND c.kind='quiz'
 JOIN public.content_revisions r ON r.id=c.public_revision_id AND r.content_id=c.id AND r.kind='quiz'
 JOIN public.quiz_revisions v ON v.revision_id=r.id AND v.kind='quiz'
 WHERE q.id=$1 AND q.deleted_at IS NULL AND q.is_hidden=false
 AND q.track IN ('dsa','beyond-leetcode') AND c.track=q.track AND c.author_id=q.author_id
 AND EXISTS (SELECT 1 FROM public.content_reviews cr JOIN public.review_decisions d ON d.review_id=cr.id
 WHERE cr.content_id=c.id AND cr.revision_id=r.id AND cr.state='decided' AND d.decision_type='approved')`

func currentQuiz(ctx context.Context, db quizSQLReader, id string) (quiz.Snapshot, error) {
	var s quiz.Snapshot
	r, err := scanClassifiedRevision(db.QueryRowContext(ctx, quizCurrentSQL, id), &s.Track, &s.QuizID, &s.ContentID, &s.Track)
	if errors.Is(err, sql.ErrNoRows) {
		return quiz.Snapshot{}, quiz.ErrNotFound
	}
	if err != nil {
		return quiz.Snapshot{}, quizStorageError(ctx, err)
	}
	if s.QuizID != id || !quizUUID(s.ContentID) || r.ContentID() != s.ContentID || !s.Track.Valid() || s.Track != r.Track() {
		return quiz.Snapshot{}, quiz.ErrUnavailable
	}
	s.Published, s.Revision = true, r
	if ctx.Err() != nil {
		return quiz.Snapshot{}, quiz.ErrUnavailable
	}
	return s, nil
}

func (s *QuizEvaluation) Current(ctx context.Context, id string) (quiz.Snapshot, error) {
	if !quizUUID(id) {
		return quiz.Snapshot{}, quiz.ErrInvalid
	}
	if s == nil || s.primary == nil || ctx.Err() != nil {
		return quiz.Snapshot{}, quiz.ErrUnavailable
	}
	return currentQuiz(ctx, s.primary, id)
}

type quizAttemptTx struct {
	owner                        *QuizEvaluation
	tx                           *sql.Tx
	quizID, contentID, attemptID string
	active                       bool
	failed                       error
	qualifyingAttempt            string
}

func (t *quizAttemptTx) check(ctx context.Context) error {
	if !t.active || ctx.Err() != nil {
		return quiz.ErrUnavailable
	}
	return t.failed
}
func (t *quizAttemptTx) poison(err *error) {
	if *err != nil {
		if t.failed == nil {
			t.failed = *err
		}
	}
}

// Lock order: Quiz, owning anchor, then global attempt key. Every callback uses
// this primary sql.Tx. Errors poison it even when a callback ignores a write error.
func (s *QuizEvaluation) WithQuiz(ctx context.Context, id string, fn func(quiz.AttemptTx) error) error {
	if !quizUUID(id) || fn == nil {
		return quiz.ErrInvalid
	}
	if s == nil || s.primary == nil || ctx.Err() != nil {
		return quiz.ErrUnavailable
	}
	tx, err := s.primary.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return quiz.ErrUnavailable
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `SELECT set_config('lock_timeout','2s',true),set_config('statement_timeout','3s',true)`); err != nil {
		return quiz.ErrUnavailable
	}
	var locked string
	if err = tx.QueryRowContext(ctx, `SELECT id::text FROM public.quizzes WHERE id=$1 FOR UPDATE`, id).Scan(&locked); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return quiz.ErrNotFound
		}
		return quiz.ErrUnavailable
	}
	var content string
	if err = tx.QueryRowContext(ctx, `SELECT id::text FROM public.review_contents WHERE quiz_id=$1 AND kind='quiz' FOR UPDATE`, id).Scan(&content); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return quiz.ErrNotFound
		}
		return quiz.ErrUnavailable
	}
	t := &quizAttemptTx{owner: s, tx: tx, quizID: id, contentID: content, active: true}
	defer func() { t.active = false }()
	err = fn(t)
	t.active = false
	if err != nil {
		return quizStorageError(ctx, err)
	}
	if t.failed != nil {
		return quizStorageError(ctx, t.failed)
	}
	if ctx.Err() != nil {
		return quiz.ErrUnavailable
	}
	if s.capture && t.qualifyingAttempt != "" {
		if err = captureQualifiedQuiz(ctx, tx, t.qualifyingAttempt); err != nil {
			return quiz.ErrUnavailable
		}
	}
	return quizStorageError(ctx, tx.Commit())
}

func (t *quizAttemptTx) Current(ctx context.Context) (s quiz.Snapshot, err error) {
	defer t.poison(&err)
	if err = t.check(ctx); err != nil {
		return
	}
	return currentQuiz(ctx, t.tx, t.quizID)
}

func (t *quizAttemptTx) Revision(ctx context.Context, id string) (r reviewlifecycle.QuizRevision, err error) {
	defer t.poison(&err)
	if err = t.check(ctx); err != nil {
		return
	}
	if !quizUUID(id) {
		return r, quiz.ErrInvalid
	}
	var track contenttrack.Track
	r, err = scanClassifiedRevision(t.tx.QueryRowContext(ctx, `SELECT c.track,`+quizRevisionColumns+` FROM public.content_revisions r JOIN public.review_contents c ON c.id=r.content_id AND c.kind='quiz' JOIN public.quiz_revisions v ON v.revision_id=r.id AND v.kind='quiz' WHERE r.content_id=$1 AND r.id=$2 AND r.kind='quiz'`, t.contentID, id), &track, &track)
	if err != nil || r.ID() != id || r.ContentID() != t.contentID {
		return reviewlifecycle.QuizRevision{}, quiz.ErrUnavailable
	}
	return r, quizStorageError(ctx, nil)
}

const quizAttemptReadSQL = `SELECT a.user_id::text,a.quiz_id::text,a.content_id::text,a.revision_id::text,a.attempt_id::text,a.selected_option,a.correct,a.track,
 a.event_id,a.publication_id,a.occurred_at,a.payload,
 EXISTS (SELECT 1 FROM public.outbox_facts f JOIN public.outbox_publications p ON p.fact_id=f.id
 WHERE f.id=a.event_id AND f.event_id=a.event_id AND p.id=a.publication_id AND p.payload=a.payload
 AND f.producer='problem' AND f.kind='quiz-attempt' AND f.aggregate_key=a.attempt_id::text
 AND f.source='astracode/problem-service' AND f.fact_time=a.occurred_at
 AND f.mapping_version='problem-quiz-evaluation-v1' AND f.mapping_fingerprint=$2
 AND p.full_type='astracode.quiz.answered.v1' AND p.destination='astracode.problem.events'
 AND p.message_key=a.attempt_id::text AND p.lane='quiz-evaluation.v1')
 FROM public.quiz_evaluation_attempts a WHERE a.attempt_id=$1 FOR UPDATE OF a`

func (t *quizAttemptTx) FindAttempt(ctx context.Context, id string) (r quiz.Receipt, found bool, err error) {
	defer t.poison(&err)
	if err = t.check(ctx); err != nil {
		return
	}
	if !quizUUID(id) || (t.attemptID != "" && t.attemptID != id) {
		return r, false, quiz.ErrInvalid
	}
	if _, err = t.tx.ExecContext(ctx, `INSERT INTO public.quiz_evaluation_attempt_keys(attempt_id) VALUES($1) ON CONFLICT DO NOTHING`, id); err != nil {
		return r, false, quiz.ErrUnavailable
	}
	var key string
	if err = t.tx.QueryRowContext(ctx, `SELECT attempt_id::text FROM public.quiz_evaluation_attempt_keys WHERE attempt_id=$1 FOR UPDATE`, id).Scan(&key); err != nil || key != id {
		return r, false, quiz.ErrUnavailable
	}
	t.attemptID = id
	var content, eventID, publicationID, occurred string
	var payload []byte
	var exists bool
	err = t.tx.QueryRowContext(ctx, quizAttemptReadSQL, id, t.owner.registry.Fingerprint()).Scan(&r.UserID, &r.QuizID, &content, &r.RevisionID, &r.AttemptID, &r.SelectedOption, &r.Correct, &r.Track, &eventID, &publicationID, &occurred, &payload, &exists)
	if errors.Is(err, sql.ErrNoRows) {
		return quiz.Receipt{}, false, nil
	}
	if err != nil {
		return quiz.Receipt{}, false, quiz.ErrUnavailable
	}
	// Cross-Quiz UUID reuse is a conflict; no foreign receipt reaches the caller.
	if r.QuizID != t.quizID {
		return quiz.Receipt{}, false, quiz.ErrConflict
	}
	if content != t.contentID || r.AttemptID != id || !exists || validateQuizReceipt(r) != nil {
		return quiz.Receipt{}, false, quiz.ErrUnavailable
	}
	if err = t.owner.validateSavedQuizEvent(r, eventID, publicationID, occurred, payload); err != nil {
		return quiz.Receipt{}, false, err
	}
	return r, true, quizStorageError(ctx, nil)
}

func validateQuizReceipt(r quiz.Receipt) error {
	if !quizUUID(r.UserID) || !quizUUID(r.QuizID) || !quizUUID(r.RevisionID) || !quizUUID(r.AttemptID) || r.SelectedOption < 1 || r.SelectedOption > 4 || !r.Track.Valid() {
		return quiz.ErrInvalid
	}
	return nil
}

const quizAttemptInsertSQL = `INSERT INTO public.quiz_evaluation_attempts
 (attempt_id,user_id,quiz_id,content_id,revision_id,selected_option,correct,track,event_id,publication_id,occurred_at,payload)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)`

func (t *quizAttemptTx) InsertAttemptAndEnqueue(ctx context.Context, r quiz.Receipt) (err error) {
	defer t.poison(&err)
	if err = t.check(ctx); err != nil {
		return
	}
	if validateQuizReceipt(r) != nil || r.QuizID != t.quizID || r.AttemptID != t.attemptID {
		return quiz.ErrInvalid
	}
	snapshot, err := t.Current(ctx)
	if err != nil {
		return err
	}
	// No evaluation here: the immutable application result is stored verbatim.
	if snapshot.Revision.ID() != r.RevisionID || snapshot.Track != r.Track {
		return quiz.ErrConflict
	}
	var now time.Time
	if err = t.tx.QueryRowContext(ctx, `SELECT clock_timestamp()`).Scan(&now); err != nil {
		return quiz.ErrUnavailable
	}
	prepared, err := t.owner.prepareQuizEvent(ctx, r, uuid.NewString(), uuid.NewString(), now)
	if err != nil {
		return err
	}
	record := prepared.Records()[0]
	if _, err = t.tx.ExecContext(ctx, quizAttemptInsertSQL, r.AttemptID, r.UserID, r.QuizID, t.contentID, r.RevisionID, r.SelectedOption, r.Correct, string(r.Track), record.Fact.EventID, record.Input.ID, record.Fact.Time.UTC().Format(time.RFC3339Nano), record.Input.Payload); err != nil {
		return quiz.ErrUnavailable
	}
	if err = t.owner.store.Enqueue(ctx, t.tx, prepared); err != nil {
		return quiz.ErrUnavailable
	}
	if t.owner.capture && r.Correct && r.Track.Valid() {
		t.qualifyingAttempt = r.AttemptID
	}
	return quizStorageError(ctx, nil)
}

func (s *QuizEvaluation) Publications() shared.Store { return s.store }
