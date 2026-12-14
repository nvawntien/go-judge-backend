package postgres

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	quiz "go-judge-system/services/problem/internal/application/usecase/quiz"
	"testing"
	"time"
)

func TestQuizRecoveryPostgres(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	s, e := NewQuizEvaluationWithRecovery(db)
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	svc := quiz.New(s, s, time.Now)
	read := func(n int64) []QualifiedQuizFact {
		t.Helper()
		p, e := s.ReadQualifiedQuizFacts(ctx, n, 100)
		if e != nil {
			t.Fatal(e)
		}
		return p
	}
	f := publishQuizEvaluationFixture(t, db, nil)
	a := quizEvaluationAnswer(f)
	for i := 0; i < 2; i++ {
		if _, e := svc.Evaluate(ctx, a); e != nil {
			t.Fatal(e)
		}
	}
	p := read(0)
	saved := quizEvaluationStored(t, db, a.AttemptID)
	hash := sha256.Sum256(saved.payload)
	if len(p) != 1 || p[0].AttemptID != a.AttemptID || p[0].Key != a.AttemptID || p[0].EventID != saved.event || !bytes.Equal(p[0].Value, saved.payload) || !bytes.Equal(p[0].Digest, hash[:]) {
		t.Fatal("original evidence mismatch")
	}
	if _, e := db.Exec(`UPDATE quizzes SET is_hidden=true,deleted_at=clock_timestamp() WHERE id=$1`, f.quiz); e != nil {
		t.Fatal(e)
	}
	if _, e := svc.Evaluate(ctx, a); e == nil {
		t.Fatal("hidden replay")
	}
	if len(read(0)) != 1 {
		t.Fatal("history revoked")
	}
	f = publishQuizEvaluationFixture(t, db, nil)
	a = quizEvaluationAnswer(f)
	a.SelectedOption = 2
	if _, e := svc.Evaluate(ctx, a); e != nil {
		t.Fatal(e)
	}
	if len(read(0)) != 1 {
		t.Fatal("incorrect credit")
	}
	if _, e := db.Exec(`UPDATE quiz_practice_cursor SET last_position=2 WHERE singleton`); e != nil {
		t.Fatal(e)
	}
	if page, e := s.ReadQualifiedQuizFacts(ctx, 2, 100); e == nil || page != nil {
		t.Fatal("missing tail accepted")
	}
	if _, e := db.Exec(`UPDATE quiz_practice_cursor SET last_position=1 WHERE singleton`); e != nil {
		t.Fatal(e)
	}
	if len(read(1)) != 0 {
		t.Fatal("caught up")
	}
	// Delay one actual answer after enqueue. A different Quiz can commit first.
	slow := publishQuizEvaluationFixture(t, db, nil)
	fast := publishQuizEvaluationFixture(t, db, nil)
	slowAnswer := quizEvaluationAnswer(slow)
	ready, release := make(chan struct{}), make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- s.WithQuiz(ctx, slow.quiz, func(tx quiz.AttemptTx) error {
			_, _, err := tx.FindAttempt(ctx, slowAnswer.AttemptID)
			if err == nil {
				err = tx.InsertAttemptAndEnqueue(ctx, quiz.Receipt{UserID: slowAnswer.Actor.UserID, QuizID: slowAnswer.QuizID, RevisionID: slowAnswer.RevisionID, AttemptID: slowAnswer.AttemptID, SelectedOption: 1, Correct: true, Track: "dsa"})
			}
			close(ready)
			<-release
			return err
		})
	}()
	<-ready
	fastAnswer := quizEvaluationAnswer(fast)
	if _, err := svc.Evaluate(ctx, fastAnswer); err != nil {
		close(release)
		t.Fatal(err)
	}
	page := read(1)
	if len(page) != 1 || page[0].AttemptID != fastAnswer.AttemptID {
		close(release)
		t.Fatal("late commit leaked")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	page = read(2)
	if len(page) != 1 || page[0].AttemptID != slowAnswer.AttemptID {
		t.Fatal("late commit skipped")
	}
	// An application rollback after enqueue must retain neither receipt nor position.
	rollback := publishQuizEvaluationFixture(t, db, nil)
	ra := quizEvaluationAnswer(rollback)
	err := s.WithQuiz(ctx, rollback.quiz, func(tx quiz.AttemptTx) error {
		if _, _, e := tx.FindAttempt(ctx, ra.AttemptID); e != nil {
			return e
		}
		if e := tx.InsertAttemptAndEnqueue(ctx, quiz.Receipt{UserID: ra.Actor.UserID, QuizID: ra.QuizID, RevisionID: ra.RevisionID, AttemptID: ra.AttemptID, SelectedOption: 1, Correct: true, Track: "dsa"}); e != nil {
			return e
		}
		return errors.New("forced rollback")
	})
	if err == nil || len(read(3)) != 0 {
		t.Fatal("rollback consumed position")
	}
	if _, e := svc.Evaluate(ctx, ra); e != nil {
		t.Fatal(e)
	}
	if page = read(3); len(page) != 1 || page[0].AttemptID != ra.AttemptID {
		t.Fatal("rollback retry")
	}

	for _, v := range [][2]int64{{-1, 1}, {0, 0}, {0, 101}, {10, 1}} {
		if _, e := s.ReadQualifiedQuizFacts(ctx, v[0], int(v[1])); e == nil {
			t.Fatal(v)
		}
	}
	c, cancel := context.WithCancel(ctx)
	cancel()
	if _, e := s.ReadQualifiedQuizFacts(c, 0, 1); e == nil {
		t.Fatal("cancel")
	}
	// Missing singleton faults the final capture after receipt and Outbox enqueue.
	broken := publishQuizEvaluationFixture(t, db, nil)
	ba := quizEvaluationAnswer(broken)
	if _, e := db.Exec(`DELETE FROM quiz_practice_cursor`); e != nil {
		t.Fatal(e)
	}
	if _, e := svc.Evaluate(ctx, ba); e == nil {
		t.Fatal("capture failure committed")
	}
	attempts, facts, pubs := quizEvaluationCount(t, db, ba.AttemptID)
	if attempts != 0 || facts != 0 || pubs != 0 {
		t.Fatal("capture failure leaked evidence")
	}
	if _, e := db.Exec(`INSERT INTO quiz_practice_cursor VALUES(true,4)`); e != nil {
		t.Fatal(e)
	}

	// Fault injection uses ordinary fixture INSERT grants. The immutable reference
	// cannot be repaired by the runtime. A digest mismatch must fail the entire page.
	legacy, e := NewQuizEvaluation(db)
	if e != nil {
		t.Fatal(e)
	}
	lf := publishQuizEvaluationFixture(t, db, nil)
	la := quizEvaluationAnswer(lf)
	if _, e := quiz.New(legacy, legacy, time.Now).Evaluate(ctx, la); e != nil {
		t.Fatal(e)
	}
	if _, e := db.Exec(`WITH next AS (UPDATE quiz_practice_cursor SET last_position=last_position+1 WHERE singleton RETURNING last_position)
 INSERT INTO quiz_practice_facts SELECT next.last_position,a.attempt_id,a.event_id,a.publication_id,decode(repeat('00',32),'hex')
 FROM next CROSS JOIN quiz_evaluation_attempts a WHERE a.attempt_id=$1`, la.AttemptID); e != nil {
		t.Fatal(e)
	}
	if page, e := s.ReadQualifiedQuizFacts(ctx, 4, 100); e == nil || page != nil {
		t.Fatal("corrupt digest accepted")
	}

}
