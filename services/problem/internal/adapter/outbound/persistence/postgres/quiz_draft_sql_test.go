package postgres

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
	"sync"
	"testing"
)

func TestQuizDraftPostgres(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	store, _ := NewQuizDraftStore(db)
	ctx := context.Background()
	author, quiz, content := uuid.NewString(), uuid.NewString(), uuid.NewString()
	revision := func(n int64) reviewlifecycle.QuizRevision {
		r, e := reviewlifecycle.NewQuizRevision(uuid.NewString(), content, n, "dsa", "Question", []string{"a", "b", "c", "d"}, 1, "Explanation")
		if e != nil {
			t.Fatal(e)
		}
		return r
	}
	first := revision(1)
	if e := store.Save(ctx, author, quiz, "", first); e != nil {
		t.Fatal(e)
	}
	if e := store.Save(ctx, author, quiz, "", first); e != nil {
		t.Fatal("create replay", e)
	}
	second := revision(2)
	for _, c := range []struct {
		a, q, e string
		r       reviewlifecycle.QuizRevision
	}{{uuid.NewString(), quiz, first.ID(), second}, {author, uuid.NewString(), first.ID(), second}, {author, quiz, uuid.NewString(), second}, {author, quiz, first.ID(), revision(3)}} {
		if e := store.Save(ctx, c.a, c.q, c.e, c.r); !errors.Is(e, reviewlifecycle.ErrConflict) {
			t.Fatal("binding", e)
		}
	}
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); errs <- store.Save(ctx, author, quiz, first.ID(), second) }()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		if e != nil {
			t.Fatal("concurrent retry", e)
		}
	}
	changed, _ := reviewlifecycle.NewQuizRevision(second.ID(), content, 2, "dsa", "Changed", []string{"a", "b", "c", "d"}, 1, "Explanation")
	if e := store.Save(ctx, author, quiz, first.ID(), changed); !errors.Is(e, reviewlifecycle.ErrConflict) {
		t.Fatal("changed replay", e)
	}
	collision, _ := reviewlifecycle.NewQuizRevision(first.ID(), content, 3, "dsa", "Collision", []string{"a", "b", "c", "d"}, 1, "Explanation")
	if e := store.Save(ctx, author, quiz, second.ID(), collision); !errors.Is(e, reviewlifecycle.ErrUnavailable) {
		t.Fatal("immutable collision", e)
	}
	var pointer string
	if e := db.QueryRow(`SELECT draft_revision_id::text FROM public.review_contents WHERE id=$1`, content).Scan(&pointer); e != nil || pointer != second.ID() {
		t.Fatal("rollback pointer", e)
	}
	var count int
	var public, review *string
	if e := db.QueryRow(`SELECT count(*) FROM public.content_revisions WHERE content_id=$1`, content).Scan(&count); e != nil || count != 2 {
		t.Fatal(count, e)
	}
	if e := db.QueryRow(`SELECT public_revision_id::text,current_review_id::text FROM public.review_contents WHERE id=$1`, content).Scan(&public, &review); e != nil || public != nil || review != nil {
		t.Fatal("unexpected publication/admission", e)
	}
	if _, e := db.Exec(`UPDATE public.quizzes SET is_hidden=true WHERE id=$1`, quiz); e != nil {
		t.Fatal(e)
	}
	if e := store.Save(ctx, author, quiz, second.ID(), revision(3)); !errors.Is(e, reviewlifecycle.ErrConflict) {
		t.Fatal("hidden", e)
	}
	if _, e := db.Exec(`UPDATE public.quizzes SET is_hidden=false,deleted_at=clock_timestamp() WHERE id=$1`, quiz); e != nil {
		t.Fatal(e)
	}
	if e := store.Save(ctx, author, quiz, second.ID(), revision(3)); !errors.Is(e, reviewlifecycle.ErrConflict) {
		t.Fatal("deleted", e)
	}
	// Synthetic admission establishes a real locked lifecycle state, not eligibility acceptance.
	f := newPublicationSQLCase(t, db)
	f.submitCommitted(t)
	var busyQuiz string
	if e := db.QueryRow(`SELECT quiz_id::text FROM public.review_contents WHERE id=$1`, f.content).Scan(&busyQuiz); e != nil {
		t.Fatal(e)
	}
	busyRevision, e := reviewlifecycle.NewQuizRevision(uuid.NewString(), f.content, 2, "dsa", "Busy", []string{"a", "b", "c", "d"}, 1, "Explanation")
	if e != nil {
		t.Fatal(e)
	}
	if e = store.Save(ctx, f.author, busyQuiz, f.revision, busyRevision); !errors.Is(e, reviewlifecycle.ErrConflict) {
		t.Fatal("submitted draft editing", e)
	}
	c, cancel := context.WithCancel(ctx)
	cancel()
	if e := store.Save(c, author, quiz, second.ID(), revision(3)); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}

// Save retains the DSA-only writer for existing import fixtures.
func (s *QuizDraftStore) Save(ctx context.Context, author, quiz, expected string, r reviewlifecycle.QuizRevision) error {
	if r.Track() != "dsa" {
		return reviewlifecycle.ErrInvalid
	}
	return s.SaveAuthorized(ctx, author, quiz, expected, r, func() error { return nil })
}
