package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"go-judge-system/pkg/practicehistory"

	quiz "go-judge-system/services/problem/internal/application/usecase/quiz"
)

// NewQuizEvaluationWithRecovery enables capture after the owning schema and all
// answer writers have been upgraded. Legacy constructors preserve rollout compatibility.
func NewQuizEvaluationWithRecovery(primary *sql.DB) (*QuizEvaluation, error) {
	s, err := NewQuizEvaluation(primary)
	if err == nil {
		s.capture = true
	}
	return s, err
}

// This is the last write after the application callback. The counter lock is
// retained until commit, so a late transaction can never fall below a cursor.
func captureQualifiedQuiz(ctx context.Context, tx *sql.Tx, attempt string) error {
	result, err := tx.ExecContext(ctx, `WITH next AS (
 UPDATE public.quiz_practice_cursor SET last_position=last_position+1 WHERE singleton RETURNING last_position
 ) INSERT INTO public.quiz_practice_facts(position,attempt_id,event_id,publication_id,digest)
 SELECT next.last_position,a.attempt_id,a.event_id,a.publication_id,sha256(a.payload)
 FROM next CROSS JOIN public.quiz_evaluation_attempts a
 WHERE a.attempt_id=$1 AND a.correct AND a.track IN ('dsa','beyond-leetcode')`, attempt)
	if err != nil {
		return quiz.ErrUnavailable
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 {
		return quiz.ErrUnavailable
	}
	return nil
}

type QualifiedQuizFact = practicehistory.Row

// ReadQualifiedQuizFacts returns only retained original evidence. Current Quiz
// visibility and mutable revision pointers never participate in historical credit.
func (s *QuizEvaluation) ReadQualifiedQuizFacts(ctx context.Context, after int64, limit int) ([]QualifiedQuizFact, error) {
	if after < 0 || limit < 1 || limit > 100 {
		return nil, quiz.ErrInvalid
	}
	if s == nil || s.primary == nil || ctx.Err() != nil {
		return nil, quiz.ErrUnavailable
	}
	tx, err := s.primary.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return nil, quiz.ErrUnavailable
	}
	defer tx.Rollback()
	var last int64
	if tx.QueryRowContext(ctx, `SELECT last_position FROM public.quiz_practice_cursor WHERE singleton`).Scan(&last) != nil || last < after {
		return nil, quiz.ErrUnavailable
	}
	queryAfter := after
	tailOnly := after == last && last > 0
	if tailOnly {
		queryAfter--
	}
	rows, err := tx.QueryContext(ctx, `SELECT h.position,h.attempt_id::text,h.event_id,h.publication_id,h.digest,
 a.user_id::text,a.quiz_id::text,a.revision_id::text,a.selected_option,a.correct,a.track,a.occurred_at,a.payload,
 p.message_key,p.payload,
 (a.event_id=h.event_id AND a.publication_id=h.publication_id AND f.event_id=h.event_id
 AND f.producer='problem' AND f.kind='quiz-attempt' AND f.aggregate_key=h.attempt_id::text
 AND f.source='astracode/problem-service' AND f.fact_time=a.occurred_at
 AND f.mapping_version='problem-quiz-evaluation-v1' AND f.mapping_fingerprint=$3
 AND p.fact_id=f.id AND p.full_type='astracode.quiz.answered.v1'
 AND p.destination='astracode.problem.events' AND p.lane='quiz-evaluation.v1')
 FROM public.quiz_practice_facts h
 LEFT JOIN public.quiz_evaluation_attempts a ON a.attempt_id=h.attempt_id
 LEFT JOIN public.outbox_facts f ON f.id=h.event_id
 LEFT JOIN public.outbox_publications p ON p.id=h.publication_id
 WHERE h.position>$1 ORDER BY h.position LIMIT $2`, queryAfter, limit, s.registry.Fingerprint())
	if err != nil {
		return nil, quiz.ErrUnavailable
	}
	defer rows.Close()
	result := make([]QualifiedQuizFact, 0, limit)
	for rows.Next() {
		var h QualifiedQuizFact
		var r quiz.Receipt
		var publication, occurred string
		var receiptPayload []byte
		var valid bool
		if rows.Scan(&h.Position, &h.AttemptID, &h.EventID, &publication, &h.Digest, &r.UserID, &r.QuizID, &r.RevisionID, &r.SelectedOption, &r.Correct, &r.Track, &occurred, &receiptPayload, &h.Key, &h.Value, &valid) != nil {
			return nil, quiz.ErrUnavailable
		}
		r.AttemptID = h.AttemptID
		digest := sha256.Sum256(h.Value)
		if !valid || h.Position != queryAfter+int64(len(result))+1 || h.Position > last || h.Key != h.AttemptID || !r.Correct || validateQuizReceipt(r) != nil || !bytes.Equal(h.Digest, digest[:]) || !bytes.Equal(receiptPayload, h.Value) || s.validateSavedQuizEvent(r, h.EventID, publication, occurred, h.Value) != nil {
			return nil, quiz.ErrUnavailable
		}
		result = append(result, h)
	}
	expected := last - queryAfter
	if expected > int64(limit) {
		expected = int64(limit)
	}
	if rows.Err() != nil || int64(len(result)) != expected || rows.Close() != nil || ctx.Err() != nil {
		return nil, quiz.ErrUnavailable
	}
	if tx.Commit() != nil || ctx.Err() != nil {
		return nil, quiz.ErrUnavailable
	}
	if tailOnly {
		return []QualifiedQuizFact{}, nil
	}
	return result, nil
}
