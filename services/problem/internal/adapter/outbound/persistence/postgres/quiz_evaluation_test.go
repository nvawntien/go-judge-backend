package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/requestctx"
	moderation "go-judge-system/services/problem/internal/adapter/outbound/outbox"
	quiz "go-judge-system/services/problem/internal/application/usecase/quiz"
)

type quizEvaluationMock struct {
	store                                            *QuizEvaluation
	mock                                             sqlmock.Sqlmock
	quizID, contentID, revisionID, userID, attemptID string
}

func newQuizEvaluationMock(t *testing.T) *quizEvaluationMock {
	t.Helper()
	db, m, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		if err := m.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
	})
	s, err := NewQuizEvaluation(db)
	if err != nil {
		t.Fatal(err)
	}
	return &quizEvaluationMock{s, m, uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()}
}

func (f *quizEvaluationMock) current(options, question string) *sqlmock.Rows {
	return sqlmock.NewRows([]string{"quiz", "content", "track", "revision", "revision_content", "number", "validator", "question", "options", "correct", "explanation"}).AddRow(f.quizID, f.contentID, "dsa", f.revisionID, f.contentID, int64(1), "quiz-v1", question, []byte(options), 2, "PRIVATE_EXPLANATION")
}

func (f *quizEvaluationMock) locks() {
	f.mock.ExpectBegin()
	f.mock.ExpectExec("SELECT set_config").WillReturnResult(sqlmock.NewResult(0, 1))
	f.mock.ExpectQuery(regexp.QuoteMeta(`SELECT id::text FROM public.quizzes WHERE id=$1 FOR UPDATE`)).WithArgs(f.quizID).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(f.quizID))
	f.mock.ExpectQuery(regexp.QuoteMeta(`SELECT id::text FROM public.review_contents WHERE quiz_id=$1 AND kind='quiz' FOR UPDATE`)).WithArgs(f.quizID).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(f.contentID))
}

func (f *quizEvaluationMock) expectCurrent() {
	f.mock.ExpectQuery(regexp.QuoteMeta(quizCurrentSQL)).WithArgs(f.quizID).WillReturnRows(f.current(`["a","b","c","d"]`, "Question"))
}
func (f *quizEvaluationMock) key() {
	f.mock.ExpectExec("INSERT INTO public.quiz_evaluation_attempt_keys").WithArgs(f.attemptID).WillReturnResult(sqlmock.NewResult(0, 1))
	f.mock.ExpectQuery("SELECT attempt_id::text FROM public.quiz_evaluation_attempt_keys").WithArgs(f.attemptID).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(f.attemptID))
}
func (f *quizEvaluationMock) missing() {
	f.key()
	f.mock.ExpectQuery(regexp.QuoteMeta(quizAttemptReadSQL)).WithArgs(f.attemptID, f.store.registry.Fingerprint()).WillReturnRows(sqlmock.NewRows([]string{"user"}))
}
func (f *quizEvaluationMock) receipt() quiz.Receipt {
	return quiz.Receipt{UserID: f.userID, QuizID: f.quizID, RevisionID: f.revisionID, AttemptID: f.attemptID, SelectedOption: 2, Correct: true, Track: contenttrack.DSA}
}
func (f *quizEvaluationMock) answer() quiz.Answer {
	return quiz.Answer{Actor: quiz.Actor{UserID: f.userID, Role: rbac.RoleUser}, QuizID: f.quizID, RevisionID: f.revisionID, AttemptID: f.attemptID, SelectedOption: 2}
}

func TestQuizEvaluationCurrentRejectsCorruptImmutableRevision(t *testing.T) {
	for _, test := range []struct{ name, options, question string }{
		{"canonical", `["a","b","c","d"]`, "Question"},
		{"question normalization", `["a","b","c","d"]`, " Question"},
		{"option normalization", `[" a","b","c","d"]`, "Question"},
		{"null option", `["a",null,"c","d"]`, "Question"},
		{"wrong cardinality", `["a","b","c"]`, "Question"},
		{"duplicate option", `["a","a","c","d"]`, "Question"},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := newQuizEvaluationMock(t)
			f.mock.ExpectQuery(regexp.QuoteMeta(quizCurrentSQL)).WithArgs(f.quizID).WillReturnRows(f.current(test.options, test.question))
			snapshot, err := f.store.Current(context.Background(), f.quizID)
			if test.name == "canonical" {
				if err != nil || snapshot.ContentID == snapshot.QuizID || snapshot.Revision.ContentID() != f.contentID {
					t.Fatal("distinct identity mapping failed", err)
				}
				return
			}
			if err != quiz.ErrUnavailable || snapshot.Revision.ID() != "" {
				t.Fatal("corruption normalized or leaked", err)
			}
		})
	}
}

func TestQuizEvaluationCallbackAndIgnoredWriteErrorsPoisonRollback(t *testing.T) {
	for _, mode := range []string{"callback", "invalid receipt", "insert failure", "enqueue failure", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			f := newQuizEvaluationMock(t)
			f.locks()
			if mode != "callback" && mode != "canceled" {
				f.missing()
			}
			if mode == "insert failure" || mode == "enqueue failure" {
				f.expectCurrent()
				f.mock.ExpectQuery("SELECT clock_timestamp").WillReturnRows(sqlmock.NewRows([]string{"now"}).AddRow(time.Now().UTC()))
				insert := f.mock.ExpectExec(regexp.QuoteMeta(quizAttemptInsertSQL))
				if mode == "insert failure" {
					insert.WillReturnError(errors.New("PRIVATE driver diagnostics"))
				} else {
					insert.WillReturnResult(sqlmock.NewResult(0, 1))
					f.mock.ExpectExec("SELECT set_config").WillReturnError(errors.New("PRIVATE outbox diagnostics"))
				}
			}
			f.mock.ExpectRollback()
			ctx := context.Background()
			err := f.store.WithQuiz(ctx, f.quizID, func(tx quiz.AttemptTx) error {
				if mode == "callback" {
					return errors.New("PRIVATE callback")
				}
				if mode == "canceled" {
					canceled, cancel := context.WithCancel(ctx)
					cancel()
					_, _ = tx.Current(canceled)
					return nil
				}
				_, _, err := tx.FindAttempt(ctx, f.attemptID)
				if err != nil {
					return err
				}
				r := f.receipt()
				if mode == "invalid receipt" {
					r.SelectedOption = 0
				}
				_ = tx.InsertAttemptAndEnqueue(ctx, r) // Deliberately ignored.
				return nil
			})
			if err == nil || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal("ignored error committed/leaked", err)
			}
		})
	}
}

// Store expectations cover the accepted shared implementation, not a fake enqueue.
func (f *quizEvaluationMock) enqueue() {
	f.mock.ExpectExec("SELECT set_config").WillReturnResult(sqlmock.NewResult(0, 1))
	f.mock.ExpectExec("INSERT INTO outbox_registry_versions").WillReturnResult(sqlmock.NewResult(0, 1))
	f.mock.ExpectQuery("SELECT fingerprint FROM outbox_registry_versions").WillReturnRows(sqlmock.NewRows([]string{"fingerprint"}).AddRow(f.store.registry.Fingerprint()))
	f.mock.ExpectExec("INSERT INTO outbox_streams").WillReturnResult(sqlmock.NewResult(0, 1))
	f.mock.ExpectQuery("SELECT mapping_version,mapping_fingerprint,next_sequence FROM outbox_streams").WillReturnRows(sqlmock.NewRows([]string{"version", "fingerprint", "sequence"}).AddRow(QuizEvaluationRegistryVersion, f.store.registry.Fingerprint(), int64(0)))
	f.mock.ExpectExec("UPDATE outbox_streams").WillReturnResult(sqlmock.NewResult(0, 1))
	f.mock.ExpectExec("INSERT INTO outbox_facts").WillReturnResult(sqlmock.NewResult(0, 1))
	f.mock.ExpectExec("INSERT INTO outbox_publications").WillReturnResult(sqlmock.NewResult(0, 1))
}

func TestQuizEvaluationFeedbackRequiresConfirmedCommit(t *testing.T) {
	for _, commitFailure := range []bool{false, true} {
		t.Run(map[bool]string{false: "committed", true: "uncertain"}[commitFailure], func(t *testing.T) {
			f := newQuizEvaluationMock(t)
			f.locks()
			f.expectCurrent()
			f.missing()
			f.expectCurrent()
			f.mock.ExpectQuery("SELECT clock_timestamp").WillReturnRows(sqlmock.NewRows([]string{"now"}).AddRow(time.Now().UTC()))
			f.mock.ExpectExec(regexp.QuoteMeta(quizAttemptInsertSQL)).WillReturnResult(sqlmock.NewResult(0, 1))
			f.enqueue()
			commit := f.mock.ExpectCommit()
			if commitFailure {
				commit.WillReturnError(errors.New("PRIVATE lost commit reply"))
			}
			svc := quiz.New(f.store, f.store, time.Now)
			result, err := svc.Evaluate(context.Background(), f.answer())
			if commitFailure {
				if err != quiz.ErrUnavailable || result != (quiz.Result{}) {
					t.Fatal("unconfirmed feedback", result, err)
				}
				return
			}
			if err != nil || !result.Correct || result.CorrectOption != 2 || result.Explanation != "PRIVATE_EXPLANATION" {
				t.Fatal("committed feedback missing", err)
			}
		})
	}
}

func TestQuizEvaluationPostWriteCallbackFailureRollsBack(t *testing.T) {
	for _, ignored := range []bool{false, true} {
		t.Run(map[bool]string{false: "callback error", true: "ignored second write error"}[ignored], func(t *testing.T) {
			f := newQuizEvaluationMock(t)
			f.locks()
			f.missing()
			f.expectCurrent()
			f.mock.ExpectQuery("SELECT clock_timestamp").WillReturnRows(sqlmock.NewRows([]string{"now"}).AddRow(time.Now().UTC()))
			f.mock.ExpectExec(regexp.QuoteMeta(quizAttemptInsertSQL)).WillReturnResult(sqlmock.NewResult(0, 1))
			f.enqueue()
			f.mock.ExpectRollback()
			err := f.store.WithQuiz(context.Background(), f.quizID, func(tx quiz.AttemptTx) error {
				if _, _, err := tx.FindAttempt(context.Background(), f.attemptID); err != nil {
					return err
				}
				r := f.receipt()
				if err := tx.InsertAttemptAndEnqueue(context.Background(), r); err != nil {
					return err
				}
				if ignored {
					r.SelectedOption = 0
					_ = tx.InsertAttemptAndEnqueue(context.Background(), r)
					return nil
				}
				return errors.New("PRIVATE post-write callback failure")
			})
			if err == nil || strings.Contains(err.Error(), "PRIVATE") {
				t.Fatal("post-write error committed/leaked", err)
			}
		})
	}
}

func TestQuizEvaluationGlobalCollisionAndEscapedTransaction(t *testing.T) {
	f := newQuizEvaluationMock(t)
	f.locks()
	f.key()
	r := f.receipt()
	r.QuizID = uuid.NewString()
	f.mock.ExpectQuery(regexp.QuoteMeta(quizAttemptReadSQL)).WillReturnRows(sqlmock.NewRows([]string{"user", "quiz", "content", "revision", "attempt", "selected", "correct", "track", "event", "publication", "time", "payload", "exists"}).AddRow(r.UserID, r.QuizID, uuid.NewString(), r.RevisionID, r.AttemptID, 2, true, "dsa", uuid.NewString(), uuid.NewString(), "time", []byte("PRIVATE"), true))
	f.mock.ExpectRollback()
	var escaped quiz.AttemptTx
	err := f.store.WithQuiz(context.Background(), f.quizID, func(tx quiz.AttemptTx) error {
		escaped = tx
		got, found, err := tx.FindAttempt(context.Background(), f.attemptID)
		if got != (quiz.Receipt{}) || found {
			t.Fatal("foreign result leaked")
		}
		return err
	})
	if err != quiz.ErrConflict {
		t.Fatal(err)
	}
	if _, err := escaped.Current(context.Background()); err != quiz.ErrUnavailable {
		t.Fatal("escaped transaction active")
	}
}

func TestQuizEvaluationEventPrivacyCorrelationAndRegistryIsolation(t *testing.T) {
	f := newQuizEvaluationMock(t)
	before, _ := moderation.Registry()
	for _, source := range []string{"gateway", "propagated", "legacy_attempt", "internal_generated", ""} {
		ctx := requestctx.WithCorrelation(context.Background(), uuid.NewString(), source)
		p, err := f.store.prepareQuizEvent(ctx, f.receipt(), uuid.NewString(), uuid.NewString(), time.Now())
		if err != nil {
			t.Fatal(err)
		}
		record := p.Records()[0]
		var e quizEventEnvelope
		if json.Unmarshal(record.Input.Payload, &e) != nil {
			t.Fatal("invalid envelope")
		}
		if (e.CorrelationID != "") != (source == "gateway" || source == "propagated") {
			t.Fatal("inferred request correlation")
		}
		if err := f.store.validateSavedQuizEvent(f.receipt(), record.Fact.EventID, record.Input.ID, e.Time, record.Input.Payload); err != nil {
			t.Fatal(err)
		}
		if record.Input.Key != f.attemptID || record.Input.Lane != QuizEvaluationLane || record.Fact.Kind != "quiz-attempt" {
			t.Fatal("wrong route")
		}
		for _, secret := range []string{"selected_option", "correct_option", "explanation", "revision_id", "content_id"} {
			if strings.Contains(string(record.Input.Payload), secret) {
				t.Fatal("private event field", secret)
			}
		}
		data, _ := json.Marshal(f.receipt().EventData())
		for _, corrupt := range []string{strings.Replace(string(data), `"correct":true`, `"correct":null`, 1), strings.Replace(string(data), `"correct":true`, `"correct":"true"`, 1), strings.TrimSuffix(string(data), "}") + `,"correct":true}`, strings.TrimSuffix(string(data), "}") + `,"correct_option":2}`} {
			if validateQuizEventData([]byte(corrupt)) == nil {
				t.Fatal("ambiguous/private data accepted")
			}
		}
	}
	after, _ := moderation.Registry()
	if before.Version() != "problem-notification-v1" || before.Fingerprint() != after.Fingerprint() || f.store.registry.Version() == before.Version() {
		t.Fatal("moderation registry changed")
	}
}

func TestQuizCatalogOwnerClassification(t *testing.T) {
	f := newQuizEvaluationMock(t)
	reader := NewGradedQuizReader(f.store)
	for _, want := range []string{"", "medium"} {
		f.expectCurrent()
		rows := sqlmock.NewRows([]string{"difficulty"})
		if want != "" {
			rows.AddRow(want)
		}
		f.mock.ExpectQuery(regexp.QuoteMeta(quizGradeSQL)).WithArgs(f.quizID).WillReturnRows(rows)
		s, err := reader.Current(context.Background(), f.quizID)
		if err != nil || s.Difficulty != want || !s.Published {
			t.Fatal("incorrect grade", err)
		}
	}
}
