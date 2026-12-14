package postgres

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/requestctx"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase/community"
	quiz "go-judge-system/services/problem/internal/application/usecase/quiz"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

func publishQuizEvaluationFixture(t *testing.T, db *sql.DB, prior *publicationSQLCase) *publicationSQLCase {
	t.Helper()
	f, staff := claimedQuizFixture(t, db, prior)
	return approveQuizFixture(t, db, f, staff)
}
func approveQuizFixture(t *testing.T, db *sql.DB, f *publicationSQLCase, staff community.Actor) *publicationSQLCase {
	t.Helper()
	u, w := f.unit(t)
	app := community.NewModeration(NewCommunityReviewLookup(db), u, w, time.Now)
	d := reviewlifecycle.Decision{ID: uuid.NewString(), Type: "approved"}
	if _, err := app.Decide(context.Background(), staff, uuid.NewString(), f.review, d); err != nil {
		t.Fatal(err)
	}
	return f
}

// Only admission is synthetic. Structural precheck, claim, decision and publication use the owning transaction.
func claimedQuizFixture(t *testing.T, db *sql.DB, prior *publicationSQLCase) (*publicationSQLCase, community.Actor) {
	t.Helper()
	var f *publicationSQLCase
	if prior == nil {
		f = newPublicationSQLCase(t, db)
	} else {
		copy := *prior
		f = &copy
		f.revision, f.review, f.admission = uuid.NewString(), uuid.NewString(), uuid.NewString()
		f.command = f.commandFor("submit", f.author)
		f.command.RevisionID = f.revision
		tx, err := db.BeginTx(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err = tx.Exec(`SELECT author_id FROM public.review_author_admission_locks WHERE author_id=$1 FOR UPDATE`, f.author); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(`SELECT id FROM public.review_contents WHERE id=$1 FOR UPDATE`, f.content); err != nil {
			t.Fatal(err)
		}
		writer, _ := NewQuizRevisionWriter(tx)
		r, err := reviewlifecycle.NewQuizRevision(f.revision, f.content, 2, "dsa", "Replacement question", []string{"one", "two", "three", "four"}, 2, "Replacement private explanation")
		if err != nil {
			t.Fatal(err)
		}
		if err = writer.Save(context.Background(), r); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(`UPDATE public.review_contents SET draft_revision_id=$2 WHERE id=$1`, f.content, f.revision); err != nil {
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	return claimQuizDraft(t, f)
}
func claimQuizDraft(t *testing.T, f *publicationSQLCase) (*publicationSQLCase, community.Actor) {
	t.Helper()
	u, w := f.submitCommitted(t)
	if _, err := u.CompleteQuizPrecheck(context.Background(), w, quizPrecheckInput(f)); err != nil {
		t.Fatal(err)
	}
	staff := uuid.NewString()
	if _, err := u.Execute(context.Background(), f.commandFor("claim", staff), func(ctx context.Context, unit outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
		if err := unit.Claim(ctx, f.binding()); err != nil {
			return reviewlifecycle.Outcome{}, err
		}
		return reviewlifecycle.Outcome{ID: f.review}, nil
	}); err != nil {
		t.Fatal(err)
	}
	return f, community.Actor{ID: staff, Role: rbac.RoleModerator}
}

func TestQuizApprovalPostgres(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	ctx := context.Background()
	f, staff := claimedQuizFixture(t, db, nil)
	u, w := f.unit(t)
	app := community.NewModeration(NewCommunityReviewLookup(db), u, w, time.Now)
	d := reviewlifecycle.Decision{ID: uuid.NewString(), Type: "approved"}
	command := uuid.NewString()
	before := f.snapshot(t)
	checkRollback := func(t *testing.T, err error) {
		t.Helper()
		if err == nil {
			t.Fatal("unexpected approval")
		}
		f.assertCounts(t, 3, 3, "claimed")
		if !samePublicationSnapshot(before, f.snapshot(t)) {
			t.Fatal("outbox changed after rollback")
		}
		var unchanged bool
		if err := db.QueryRow(`SELECT public_revision_id IS NULL AND draft_revision_id=$2 AND
    EXISTS(SELECT 1 FROM review_reservations WHERE review_id=$3) AND
    NOT EXISTS(SELECT 1 FROM review_decisions WHERE review_id=$3)
    FROM review_contents WHERE id=$1`, f.content, f.revision, f.review).Scan(&unchanged); err != nil || !unchanged {
			t.Fatal("partial cutover", err)
		}
	}
	t.Run("foreign moderator", func(t *testing.T) {
		other := staff
		other.ID = uuid.NewString()
		_, err := app.Decide(ctx, other, command, f.review, d)
		checkRollback(t, err)
	})
	t.Run("busy quiz", func(t *testing.T) {
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if _, err = tx.Exec("SELECT id FROM quizzes WHERE id=$1 FOR UPDATE", f.quiz); err != nil {
			t.Fatal(err)
		}
		_, err = app.Decide(ctx, staff, command, f.review, d)
		checkRollback(t, err)
	})
	t.Run("hidden", func(t *testing.T) {
		if _, err := db.Exec("UPDATE quizzes SET is_hidden=true WHERE id=$1", f.quiz); err != nil {
			t.Fatal(err)
		}
		_, err := app.Decide(ctx, staff, command, f.review, d)
		checkRollback(t, err)
		if _, err = db.Exec("UPDATE quizzes SET is_hidden=false WHERE id=$1", f.quiz); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("omitted publication", func(t *testing.T) {
		_, err := u.Execute(ctx, f.commandFor("decide", staff.ID), func(ctx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
			receipt, e := tx.Decide(ctx, f.binding(), d)
			if e != nil {
				t.Fatal(e)
			}
			return reviewlifecycle.Outcome{ID: receipt.ID}, nil
		})
		checkRollback(t, err)
	})
	t.Run("failure after enqueue", func(t *testing.T) {
		_, err := u.Execute(ctx, f.commandFor("decide", staff.ID), func(ctx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
			receipt, e := tx.Decide(ctx, f.binding(), d)
			if e != nil {
				t.Fatal(e)
			}
			item := f.input
			item.Type = "astracode.problem.moderation-decided.v1"
			item.OccurrenceID, item.DecisionID, item.Decision, item.OccurredAt = d.ID, d.ID, d.Type, receipt.DecidedAt
			if e = w.Publish(ctx, []outbound.ReviewPublication{item}); e != nil {
				t.Fatal(e)
			}
			return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
		})
		checkRollback(t, err)
	})
	t.Run("deleted after lookup", func(t *testing.T) {
		deleted, actor := claimedQuizFixture(t, db, nil)
		if _, err := db.Exec("UPDATE quizzes SET deleted_at=clock_timestamp() WHERE id=$1", deleted.quiz); err != nil {
			t.Fatal(err)
		}
		_, err := u.Execute(ctx, deleted.commandFor("decide", actor.ID), func(ctx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
			_, e := tx.Decide(ctx, deleted.binding(), d)
			return reviewlifecycle.Outcome{ID: d.ID}, e
		})
		if !errors.Is(err, reviewlifecycle.ErrConflict) {
			t.Fatal("deleted quiz approval", err)
		}
		deleted.assertCounts(t, 3, 3, "claimed")
		// Retire this deliberately inconsistent live/deleted fixture before
		// subsequent tests audit the entire queue, preserving its history.
		_, err = u.Execute(ctx, deleted.commandFor("supersede", deleted.author), func(ctx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
			return reviewlifecycle.Outcome{ID: deleted.review}, tx.Supersede(ctx, deleted.binding())
		})
		if err != nil {
			t.Fatal(err)
		}
	})
	t.Run("concurrent replay", func(t *testing.T) {
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				result, err := app.Decide(ctx, staff, command, f.review, d)
				if err != nil || result.ID != d.ID {
					t.Errorf("decision: %v %v", result, err)
				}
			}()
		}
		wg.Wait()
		f.assertCounts(t, 4, 4, "decided")
		if after := f.snapshot(t); len(after) != 4 || !samePublicationSnapshot(before, after[:3]) {
			t.Fatal("expected exactly one new shared outbox publication")
		}
		var valid bool
		if err := db.QueryRow(`SELECT public_revision_id=$2 AND draft_revision_id IS NULL AND
    NOT EXISTS(SELECT 1 FROM review_reservations WHERE review_id=$3) AND
    EXISTS(SELECT 1 FROM review_decisions WHERE review_id=$3 AND id=$4 AND decision_type='approved')
    FROM review_contents WHERE id=$1`, f.content, f.revision, f.review, d.ID).Scan(&valid); err != nil || !valid {
			t.Fatal("invalid cutover", err)
		}
	})
}

func quizEvaluationAnswer(f *publicationSQLCase) quiz.Answer {
	return quiz.Answer{Actor: quiz.Actor{UserID: uuid.NewString(), Role: rbac.RoleUser}, QuizID: f.quiz, RevisionID: f.revision, AttemptID: uuid.NewString(), SelectedOption: 1}
}

type quizEvaluationEvidence struct {
	event, publication string
	payload            []byte
}

func quizEvaluationStored(t *testing.T, db *sql.DB, id string) quizEvaluationEvidence {
	t.Helper()
	var e quizEvaluationEvidence
	if err := db.QueryRow(`SELECT a.event_id,a.publication_id,a.payload FROM public.quiz_evaluation_attempts a JOIN public.outbox_facts f ON f.id=a.event_id JOIN public.outbox_publications p ON p.id=a.publication_id AND p.fact_id=f.id AND p.payload=a.payload WHERE a.attempt_id=$1`, id).Scan(&e.event, &e.publication, &e.payload); err != nil {
		t.Fatal(err)
	}
	return e
}
func quizEvaluationCount(t *testing.T, db *sql.DB, id string) (int, int, int) {
	t.Helper()
	var attempts, facts, publications int
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM public.quiz_evaluation_attempts WHERE attempt_id=$1::uuid),(SELECT count(*) FROM public.outbox_facts WHERE producer='problem' AND kind='quiz-attempt' AND aggregate_key=$1::text),(SELECT count(*) FROM public.outbox_publications WHERE full_type='astracode.quiz.answered.v1' AND message_key=$1::text)`, id).Scan(&attempts, &facts, &publications); err != nil {
		t.Fatal(err)
	}
	return attempts, facts, publications
}

func TestQuizEvaluationPostgres(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	var ready bool
	if err := db.QueryRow(`SELECT to_regclass('public.quiz_evaluation_attempts') IS NOT NULL AND EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema='public' AND table_name='quizzes' AND column_name='is_hidden')`).Scan(&ready); err != nil || !ready {
		t.Fatal("parent must install quiz-attempts.sql before invocation")
	}
	store, err := NewQuizEvaluation(db)
	if err != nil {
		t.Fatal(err)
	}
	svc := quiz.New(store, store, time.Now)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	empty := func(id string) {
		t.Helper()
		a, f, p := quizEvaluationCount(t, db, id)
		if a != 0 || f != 0 || p != 0 {
			t.Fatalf("partial write: %d/%d/%d", a, f, p)
		}
	}
	one := func(id string) {
		t.Helper()
		a, f, p := quizEvaluationCount(t, db, id)
		if a != 1 || f != 1 || p != 1 {
			t.Fatalf("duplicate/missing write: %d/%d/%d", a, f, p)
		}
	}

	t.Run("draft stays invisible and feedback event has exact private boundary", func(t *testing.T) {
		draft := newPublicationSQLCase(t, db)
		if _, err := svc.Read(ctx, quiz.Actor{}, draft.quiz); err != quiz.ErrNotFound {
			t.Fatal("NULL pointer is published", err)
		}
		f := publishQuizEvaluationFixture(t, db, nil)
		detail, err := svc.Read(ctx, quiz.Actor{}, f.quiz)
		check(err)
		wire, _ := json.Marshal(detail)
		if bytes.Contains(wire, []byte("explanation")) || bytes.Contains(wire, []byte("correct_option")) {
			t.Fatal("pre-answer key leaked")
		}
		in := quizEvaluationAnswer(f)
		requestID := uuid.NewString()
		result, err := svc.Evaluate(requestctx.WithCorrelation(ctx, requestID, "gateway"), in)
		check(err)
		if !result.Correct || result.CorrectOption != 1 || result.Explanation != "Synthetic fixture explanation" {
			t.Fatal("wrong committed revision feedback")
		}
		one(in.AttemptID)
		e := quizEvaluationStored(t, db, in.AttemptID)
		var envelope quizEventEnvelope
		check(json.Unmarshal(e.payload, &envelope))
		if envelope.Subject != in.AttemptID || envelope.CorrelationID != requestID || envelope.Data.UserID != in.Actor.UserID || envelope.Data.QuizID != f.quiz {
			t.Fatal("wrong event binding")
		}
		for _, field := range []string{"correct_option", "selected_option", "explanation", "question", "revision_id", "content_id"} {
			if bytes.Contains(e.payload, []byte(field)) {
				t.Fatal("private event field", field)
			}
		}
	})

	t.Run("concurrent replay retains one receipt and original event bytes across restart", func(t *testing.T) {
		f := publishQuizEvaluationFixture(t, db, nil)
		in := quizEvaluationAnswer(f)
		const n = 12
		results := make(chan quiz.Result, n)
		failures := make(chan error, n)
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				result, err := svc.Evaluate(ctx, in)
				if err != nil {
					failures <- err
				} else {
					results <- result
				}
			}()
		}
		wg.Wait()
		close(results)
		close(failures)
		for err := range failures {
			t.Fatal(err)
		}
		var first quiz.Result
		for result := range results {
			if first.AttemptID == "" {
				first = result
			}
			if result != first {
				t.Fatal("replay feedback changed")
			}
		}
		one(in.AttemptID)
		before := quizEvaluationStored(t, db, in.AttemptID)
		restarted, err := NewQuizEvaluation(db)
		check(err)
		got, err := quiz.New(restarted, restarted, time.Now).Evaluate(ctx, in)
		check(err)
		if got != first || !reflect.DeepEqual(before, quizEvaluationStored(t, db, in.AttemptID)) {
			t.Fatal("restart changed durable evidence")
		}
	})

	t.Run("global attempt collision across Quiz and actor never returns foreign feedback", func(t *testing.T) {
		f := publishQuizEvaluationFixture(t, db, nil)
		g := publishQuizEvaluationFixture(t, db, nil)
		a, b := quizEvaluationAnswer(f), quizEvaluationAnswer(g)
		b.AttemptID = a.AttemptID
		type outcome struct {
			in     quiz.Answer
			result quiz.Result
			err    error
		}
		out := make(chan outcome, 2)
		start := make(chan struct{})
		for _, in := range []quiz.Answer{a, b} {
			go func(in quiz.Answer) { <-start; r, e := svc.Evaluate(ctx, in); out <- outcome{in, r, e} }(in)
		}
		close(start)
		wins, conflicts := 0, 0
		var winner quiz.Answer
		for i := 0; i < 2; i++ {
			v := <-out
			if v.err == nil {
				wins++
				winner = v.in
			} else if v.err == quiz.ErrConflict && v.result == (quiz.Result{}) {
				conflicts++
			} else {
				t.Fatal("unsafe collision", v.err)
			}
		}
		if wins != 1 || conflicts != 1 {
			t.Fatal("global identity split")
		}
		one(a.AttemptID)
		changed := winner
		changed.Actor.UserID = uuid.NewString()
		if r, e := svc.Evaluate(ctx, changed); e != quiz.ErrConflict || r != (quiz.Result{}) {
			t.Fatal("actor collision feedback", e)
		}
		changed = winner
		changed.SelectedOption = 2
		if r, e := svc.Evaluate(ctx, changed); e != quiz.ErrConflict || r != (quiz.Result{}) {
			t.Fatal("selection collision feedback", e)
		}
	})

	t.Run("retained graded revision survives approved replacement", func(t *testing.T) {
		f := publishQuizEvaluationFixture(t, db, nil)
		in := quizEvaluationAnswer(f)
		first, err := svc.Evaluate(ctx, in)
		check(err)
		before := quizEvaluationStored(t, db, in.AttemptID)
		next := publishQuizEvaluationFixture(t, db, f)
		detail, err := svc.Read(ctx, quiz.Actor{}, f.quiz)
		check(err)
		if detail.RevisionID != next.revision {
			t.Fatal("replacement not current")
		}
		replayed, err := svc.Evaluate(ctx, in)
		check(err)
		if replayed != first || !reflect.DeepEqual(before, quizEvaluationStored(t, db, in.AttemptID)) {
			t.Fatal("replay regraded or republished")
		}
		stale := in
		stale.AttemptID = uuid.NewString()
		if r, e := svc.Evaluate(ctx, stale); e != quiz.ErrConflict || r != (quiz.Result{}) {
			t.Fatal("stale new answer accepted", e)
		}
		empty(stale.AttemptID)
		fresh := quizEvaluationAnswer(next)
		fresh.SelectedOption = 2
		r, err := svc.Evaluate(ctx, fresh)
		check(err)
		if !r.Correct || r.CorrectOption != 2 || r.Explanation != "Replacement private explanation" {
			t.Fatal("new revision not graded")
		}
	})

	t.Run("foreign keys reject cross Quiz anchor and retained revision drift", func(t *testing.T) {
		f := publishQuizEvaluationFixture(t, db, nil)
		g := publishQuizEvaluationFixture(t, db, nil)
		for _, mismatchedAnchor := range []bool{false, true} {
			in := quizEvaluationAnswer(f)
			tx, err := db.BeginTx(ctx, nil)
			check(err)
			_, err = tx.ExecContext(ctx, `INSERT INTO public.quiz_evaluation_attempt_keys(attempt_id) VALUES($1)`, in.AttemptID)
			check(err)
			content, revision := f.content, g.revision
			if mismatchedAnchor {
				content, revision = g.content, f.revision
			}
			_, err = tx.ExecContext(ctx, quizAttemptInsertSQL, in.AttemptID, in.Actor.UserID, f.quiz, content, revision, 1, true, "dsa", uuid.NewString(), uuid.NewString(), time.Now().UTC().Format(time.RFC3339Nano), []byte("synthetic FK witness"))
			_ = tx.Rollback()
			var state interface{ SQLState() string }
			if !errors.As(err, &state) || state.SQLState() != "23503" {
				t.Fatal("cross-binding foreign key did not reject", err)
			}
			empty(in.AttemptID)
		}
	})

	t.Run("hide and current actor rejection suppress replay without erasing approval", func(t *testing.T) {
		f := publishQuizEvaluationFixture(t, db, nil)
		in := quizEvaluationAnswer(f)
		first, err := svc.Evaluate(ctx, in)
		check(err)
		before := quizEvaluationStored(t, db, in.AttemptID)
		_, err = db.ExecContext(ctx, `UPDATE public.quizzes SET is_hidden=true WHERE id=$1`, f.quiz)
		check(err)
		if r, e := svc.Evaluate(ctx, in); e != quiz.ErrNotFound || r != (quiz.Result{}) {
			t.Fatal("hidden replay leaked", e)
		}
		if _, e := svc.Read(ctx, quiz.Actor{}, f.quiz); e != quiz.ErrNotFound {
			t.Fatal("hidden read leaked", e)
		}
		var retained string
		check(db.QueryRowContext(ctx, `SELECT public_revision_id::text FROM public.review_contents WHERE id=$1`, f.content).Scan(&retained))
		if retained != f.revision {
			t.Fatal("hide erased approval")
		}
		_, err = db.ExecContext(ctx, `UPDATE public.quizzes SET is_hidden=false WHERE id=$1`, f.quiz)
		check(err)
		// Exact application actor gate rejects a no-longer-valid supplied actor.
		// Actual session revocation remains the trusted inbound adapter's job.
		revoked := in
		revoked.Actor.Role = "revoked"
		if r, e := svc.Evaluate(ctx, revoked); e != quiz.ErrUnauthenticated || r != (quiz.Result{}) {
			t.Fatal("invalid current actor replay leaked", e)
		}
		replay, err := svc.Evaluate(ctx, in)
		check(err)
		if replay != first || !reflect.DeepEqual(before, quizEvaluationStored(t, db, in.AttemptID)) {
			t.Fatal("visibility toggle altered receipt")
		}
		_, err = db.ExecContext(ctx, `UPDATE public.quizzes SET deleted_at=clock_timestamp() WHERE id=$1`, f.quiz)
		check(err)
		if r, e := svc.Evaluate(ctx, in); e != quiz.ErrNotFound || r != (quiz.Result{}) {
			t.Fatal("deleted replay leaked", e)
		}
		one(in.AttemptID)
	})

	t.Run("publication rejection and ignored enqueue error roll back complete attempt", func(t *testing.T) {
		f := publishQuizEvaluationFixture(t, db, nil)
		in := quizEvaluationAnswer(f)
		// Deliberately incompatible stream belongs only to this synthetic attempt.
		// It forces the real shared Store to reject enqueue after the receipt INSERT.
		_, err := db.ExecContext(ctx, `INSERT INTO public.outbox_streams(producer,kind,aggregate_key,mapping_version,mapping_fingerprint) VALUES('problem','quiz-attempt',$1,'synthetic-incompatible','synthetic-incompatible')`, in.AttemptID)
		check(err)
		if r, e := svc.Evaluate(ctx, in); e != quiz.ErrUnavailable || r != (quiz.Result{}) {
			t.Fatal("publication failure feedback", e)
		}
		empty(in.AttemptID)
		err = store.WithQuiz(ctx, f.quiz, func(tx quiz.AttemptTx) error {
			_, _, err := tx.FindAttempt(ctx, in.AttemptID)
			if err != nil {
				return err
			}
			r := quiz.Receipt{UserID: in.Actor.UserID, QuizID: in.QuizID, RevisionID: in.RevisionID, AttemptID: in.AttemptID, SelectedOption: 1, Correct: true, Track: "dsa"}
			_ = tx.InsertAttemptAndEnqueue(ctx, r)
			return nil
		})
		if err != quiz.ErrUnavailable {
			t.Fatal("ignored enqueue error committed", err)
		}
		empty(in.AttemptID)
		var keys int
		check(db.QueryRowContext(ctx, `SELECT count(*) FROM public.quiz_evaluation_attempt_keys WHERE attempt_id=$1`, in.AttemptID).Scan(&keys))
		if keys != 0 {
			t.Fatal("failed attempt key survived")
		}
		_, err = db.ExecContext(ctx, `DELETE FROM public.outbox_streams WHERE producer='problem' AND kind='quiz-attempt' AND aggregate_key=$1`, in.AttemptID)
		check(err)
		_, err = svc.Evaluate(ctx, in)
		check(err)
		one(in.AttemptID)
	})

	t.Run("post-write callback and ignored validation errors roll back event too", func(t *testing.T) {
		f := publishQuizEvaluationFixture(t, db, nil)
		for _, ignored := range []bool{false, true} {
			in := quizEvaluationAnswer(f)
			err := store.WithQuiz(ctx, f.quiz, func(tx quiz.AttemptTx) error {
				if _, _, err := tx.FindAttempt(ctx, in.AttemptID); err != nil {
					return err
				}
				r := quiz.Receipt{UserID: in.Actor.UserID, QuizID: in.QuizID, RevisionID: in.RevisionID, AttemptID: in.AttemptID, SelectedOption: 1, Correct: true, Track: "dsa"}
				if err := tx.InsertAttemptAndEnqueue(ctx, r); err != nil {
					return err
				}
				if ignored {
					r.SelectedOption = 0
					_ = tx.InsertAttemptAndEnqueue(ctx, r)
					return nil
				}
				return errors.New("synthetic callback rejection after full enqueue")
			})
			if err == nil {
				t.Fatal("post-write rejection committed")
			}
			empty(in.AttemptID)
			_, err = svc.Evaluate(ctx, in)
			check(err)
			one(in.AttemptID)
		}
	})

	t.Run("Quiz and anchor locks serialize visibility and publication", func(t *testing.T) {
		f := publishQuizEvaluationFixture(t, db, nil)
		in := quizEvaluationAnswer(f)
		err := store.WithQuiz(ctx, f.quiz, func(tx quiz.AttemptTx) error {
			if _, err := tx.Current(ctx); err != nil {
				return err
			}
			for _, q := range []string{`SELECT id FROM public.quizzes WHERE id=$1 FOR UPDATE NOWAIT`, `SELECT id FROM public.review_contents WHERE quiz_id=$1 FOR UPDATE NOWAIT`} {
				other, e := db.BeginTx(ctx, nil)
				if e != nil {
					return e
				}
				_, e = other.ExecContext(ctx, q, f.quiz)
				_ = other.Rollback()
				if e == nil {
					return errors.New("publication/visibility row not locked")
				}
				var state interface{ SQLState() string }
				if !errors.As(e, &state) || state.SQLState() != "55P03" {
					return fmt.Errorf("unexpected lock failure: %w", e)
				}
			}
			return nil
		})
		check(err)
		// Hide wins first: the evaluator must wait, then see the committed hide.
		hider, err := db.BeginTx(ctx, nil)
		check(err)
		defer hider.Rollback()
		_, err = hider.ExecContext(ctx, `UPDATE public.quizzes SET is_hidden=true WHERE id=$1`, f.quiz)
		check(err)
		done := make(chan error, 1)
		go func() {
			r, e := svc.Evaluate(ctx, in)
			if r != (quiz.Result{}) {
				done <- errors.New("uncommitted hide returned feedback")
				return
			}
			done <- e
		}()
		deadline := time.Now().Add(time.Second)
		blocked := false
		for time.Now().Before(deadline) {
			check(db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE '%SELECT id::text FROM public.quizzes%' AND pid<>pg_backend_pid())`).Scan(&blocked))
			if blocked {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		if !blocked {
			t.Fatal("evaluator did not wait for visibility lock")
		}
		check(hider.Commit())
		if e := <-done; e != quiz.ErrNotFound {
			t.Fatal("post-lock hide was not rechecked", e)
		}
		empty(in.AttemptID)
	})
}
