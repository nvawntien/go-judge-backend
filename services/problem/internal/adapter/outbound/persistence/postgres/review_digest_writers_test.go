package postgres

import (
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"go-judge-system/services/problem/internal/domain/entity"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	pg "gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Failure to create an owning identity must roll back its source row. Otherwise
// the next audited observation could never certify the complete population.
func TestReviewDigestWritersRollBackMissingAnchor(t *testing.T) {
	const author = "7987fc78-ff02-42b8-b5ae-afac7a346b54"
	anchorErr := errors.New("identity rejected")
	t.Run("problem", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		orm, err := gorm.Open(pg.New(pg.Config{Conn: db}), &gorm.Config{Logger: logger.Discard})
		if err != nil {
			t.Fatal(err)
		}
		mock.ExpectBegin()
		mock.ExpectQuery(`INSERT INTO "problems"`).WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(42))
		mock.ExpectExec(`INSERT INTO public.review_contents.*'problem'`).WithArgs(int64(42), author, "dsa").WillReturnError(anchorErr)
		mock.ExpectRollback()
		problem := entity.NewProblem("Fixture", "fixture", "description", "input", "output", entity.Easy, nil, nil, nil, nil, 1000, 256, author)
		if err := NewProblemRepository(orm).Create(t.Context(), problem); !errors.Is(err, anchorErr) || problem.ID != 0 {
			t.Fatalf("unexpected create result: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("quiz", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		const quiz = "33333333-3333-4333-8333-333333333333"
		revision, err := reviewlifecycle.NewQuizRevision("11111111-1111-4111-8111-111111111111", "22222222-2222-4222-8222-222222222222", 1, "dsa", "question", []string{"a", "b", "c", "d"}, 3, "explanation")
		if err != nil {
			t.Fatal(err)
		}
		draft, err := NewQuizDraftStore(db)
		if err != nil {
			t.Fatal(err)
		}
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta(reviewAuthorInsert)).WithArgs(author).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectQuery(regexp.QuoteMeta(reviewAuthorLock)).WithArgs(author).WillReturnRows(sqlmock.NewRows([]string{"author_id"}).AddRow(author))
		mock.ExpectQuery(`SELECT author_id::text,quiz_id::text,track,draft_revision_id::text FROM public.review_contents`).WithArgs(revision.ContentID()).WillReturnRows(sqlmock.NewRows([]string{"author", "quiz", "track", "draft"}))
		mock.ExpectExec(`INSERT INTO public.quizzes`).WithArgs(quiz, author, "dsa").WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`INSERT INTO public.review_contents.*'quiz'`).WithArgs(revision.ContentID(), quiz, author, "dsa").WillReturnError(anchorErr)
		mock.ExpectRollback()
		if err := draft.Save(t.Context(), author, quiz, "", revision); err == nil {
			t.Fatal("draft committed without anchor")
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
