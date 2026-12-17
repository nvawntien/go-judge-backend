package postgres

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

func quizWriterFixture(t *testing.T) (*QuizRevisionWriter, *sql.Tx, sqlmock.Sqlmock, reviewlifecycle.QuizRevision) {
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
	m.ExpectBegin()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	w, err := NewQuizRevisionWriter(tx)
	if err != nil {
		t.Fatal(err)
	}
	r, err := reviewlifecycle.NewQuizRevision("11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222", 7, "dsa", "question", []string{"a", "b", "c", "d"}, 3, "private explanation")
	if err != nil {
		t.Fatal(err)
	}
	return w, tx, m, r
}

func expectQuizRevisionHeader(m sqlmock.Sqlmock, r reviewlifecycle.QuizRevision) *sqlmock.ExpectedExec {
	return m.ExpectExec(regexp.QuoteMeta(insertQuizContentRevision)).WithArgs(r.ID(), r.ContentID(), int64(7))
}
func expectQuizRevisionPayload(m sqlmock.Sqlmock, r reviewlifecycle.QuizRevision) *sqlmock.ExpectedExec {
	return m.ExpectExec(regexp.QuoteMeta(insertQuizPayload)).WithArgs(r.ID(), "quiz-v1", "question", "a", "b", "c", "d", 3, "private explanation")
}

func TestQuizRevisionWriterCallerOwnsTransaction(t *testing.T) {
	w, tx, m, r := quizWriterFixture(t)
	expectQuizRevisionHeader(m, r).WillReturnResult(sqlmock.NewResult(0, 1))
	expectQuizRevisionPayload(m, r).WillReturnResult(sqlmock.NewResult(0, 1))
	// A subsequent owning operation proves Save neither commits nor rolls back.
	m.ExpectQuery("SELECT 42").WillReturnRows(sqlmock.NewRows([]string{"value"}).AddRow(42))
	m.ExpectRollback()
	if err := w.Save(context.Background(), r); err != nil {
		t.Fatal(err)
	}
	var next int
	if err := tx.QueryRowContext(context.Background(), "SELECT 42").Scan(&next); err != nil || next != 42 {
		t.Fatalf("transaction lost: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
}

func TestQuizRevisionWriterPartialFailureRequiresOwningRollback(t *testing.T) {
	for _, step := range []string{"header", "payload"} {
		t.Run(step, func(t *testing.T) {
			w, tx, m, r := quizWriterFixture(t)
			private := errors.New("private explanation driver diagnostics")
			header := expectQuizRevisionHeader(m, r)
			if step == "header" {
				header.WillReturnError(private)
			} else {
				header.WillReturnResult(sqlmock.NewResult(0, 1))
				expectQuizRevisionPayload(m, r).WillReturnError(private)
			}
			m.ExpectRollback()
			if err := w.Save(context.Background(), r); err != reviewlifecycle.ErrUnavailable {
				t.Fatalf("unsanitized or lost error: %v", err)
			}
			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestQuizRevisionWriterValidationAndCancellation(t *testing.T) {
	if w, err := NewQuizRevisionWriter(nil); w != nil || err != reviewlifecycle.ErrInvalid {
		t.Fatalf("nil transaction: %v", err)
	}
	w, tx, m, r := quizWriterFixture(t)
	m.ExpectRollback()
	if err := w.Save(context.Background(), reviewlifecycle.QuizRevision{}); err != reviewlifecycle.ErrInvalid {
		t.Fatalf("zero revision: %v", err)
	}
	var nilWriter *QuizRevisionWriter
	if err := nilWriter.Save(context.Background(), r); err != reviewlifecycle.ErrInvalid {
		t.Fatalf("nil writer: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.Save(ctx, r); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	deadline, cancelDeadline := context.WithDeadline(context.Background(), time.Unix(1, 0))
	defer cancelDeadline()
	if err := w.Save(deadline, r); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
}

// Matching the final driver parameter deterministically cancels while the
// payload write completes; no scheduling delay/timer decides this regression.
type quizFinalCancelArgument struct{ cancel context.CancelFunc }

func (a quizFinalCancelArgument) Match(value driver.Value) bool {
	if value != "private explanation" {
		return false
	}
	a.cancel()
	return true
}

func TestQuizRevisionWriterFinalCancellation(t *testing.T) {
	w, tx, m, r := quizWriterFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	expectQuizRevisionHeader(m, r).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectExec(regexp.QuoteMeta(insertQuizPayload)).WithArgs(r.ID(), "quiz-v1", "question", "a", "b", "c", "d", 3, quizFinalCancelArgument{cancel}).WillReturnResult(sqlmock.NewResult(0, 1))
	m.ExpectRollback()
	if err := w.Save(ctx, r); !errors.Is(err, context.Canceled) {
		t.Fatalf("late success: %v", err)
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
}
