package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// Test-only owner observations exercise ObserveAdmission and locked Recheck.
// They are not a substitute for authenticated account and solve adapters.
type quizObservationFixture struct{ at time.Time }

func (o quizObservationFixture) ObserveAccount(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewAccountObservation, error) {
	return outbound.ReviewAccountObservation{Request: r, Eligible: true, ObservedAt: o.at}, nil
}
func (o quizObservationFixture) ObserveSolves(_ context.Context, r outbound.ReviewAuthorityRequest) (outbound.ReviewSolveObservation, error) {
	return outbound.ReviewSolveObservation{Request: r, DistinctAccepted: 5, ObservedAt: o.at.Add(time.Millisecond)}, nil
}

func admissionFixtureInput(f *publicationSQLCase) QuizAdmissionInput {
	return QuizAdmissionInput{CommandID: uuid.NewString(), RequestID: uuid.NewString(), AdmissionID: f.admission, ReviewID: f.review, QuizID: f.quiz, RevisionID: f.revision}
}

func observeQuizFixture(t *testing.T, db *sql.DB, a community.Actor, in QuizAdmissionInput, age time.Duration) community.AdmissionEvidence {
	t.Helper()
	var now time.Time
	if err := db.QueryRow("SELECT clock_timestamp()").Scan(&now); err != nil {
		t.Fatal(err)
	}
	o := quizObservationFixture{now.Add(-age)}
	authorities := community.NewEligibilityAuthorities(NewQuizAdmissionLookup(db, a.ID, in.QuizID, in.RevisionID, in.ReviewID), o, o, 5*time.Second, func() time.Time { return o.at.Add(2 * time.Millisecond) })
	e, err := authorities.ObserveAdmission(context.Background(), a, in.RequestID, in.ReviewID, "community-eligibility-v1")
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func newAdmissionDraft(t *testing.T, db *sql.DB, author string) *publicationSQLCase {
	t.Helper()
	f := &publicationSQLCase{db: db, author: author, quiz: uuid.NewString(), content: uuid.NewString(), revision: uuid.NewString(), review: uuid.NewString(), admission: uuid.NewString()}
	draft, err := NewQuizDraftStore(db)
	if err != nil {
		t.Fatal(err)
	}
	revision, err := reviewlifecycle.NewQuizRevision(f.revision, f.content, 1, "dsa", "Draft question", []string{"one", "two", "three", "four"}, 1, "Explanation")
	if err != nil {
		t.Fatal(err)
	}
	if err = draft.Save(context.Background(), author, f.quiz, "", revision); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestQuizAdmissionPostgres(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	ctx := context.Background()
	f := newAdmissionDraft(t, db, uuid.NewString())
	u, w := f.unit(t)
	a := community.Actor{ID: f.author, Role: rbac.RoleUser}
	in := admissionFixtureInput(f)
	if _, found, err := u.FindQuizAdmission(ctx, a.ID, in); found || err != nil {
		t.Fatal(found, err)
	}
	checkEmpty := func() {
		t.Helper()
		var empty bool
		err := db.QueryRow(`SELECT current_review_id IS NULL AND NOT EXISTS(SELECT FROM content_reviews WHERE content_id=$1)
 AND NOT EXISTS(SELECT FROM review_admissions WHERE content_id=$1) AND NOT EXISTS(SELECT FROM review_reservations WHERE author_id=$2)
 FROM review_contents WHERE id=$1`, f.content, f.author).Scan(&empty)
		if err != nil || !empty {
			t.Fatal("partial admission", err)
		}
		f.assertCounts(t, 0, 0, "")
	}
	t.Run("preview requires current owned draft", func(t *testing.T) {
		for _, field := range []string{"revision", "author", "quiz", "review"} {
			bad, author := in, a.ID
			switch field {
			case "author":
				author = uuid.NewString()
			case "revision":
				bad.RevisionID = uuid.NewString()
			case "quiz":
				bad.QuizID = uuid.NewString()
			case "review":
				bad.ReviewID = uuid.NewString()
			}
			if _, err := NewQuizAdmissionLookup(db, author, bad.QuizID, bad.RevisionID, bad.ReviewID).Get(ctx, in.ReviewID); err == nil {
				t.Fatal(field)
			}
		}
		checkEmpty()
	})
	t.Run("original evidence and expiry", func(t *testing.T) {
		for _, mode := range []string{"account", "count", "request", "policy", "expired", "hidden", "publication"} {
			age := time.Second
			if mode == "expired" {
				age = 6 * time.Second
			}
			e := observeQuizFixture(t, db, a, in, age)
			writer := w
			want := reviewlifecycle.ErrUnavailable
			switch mode {
			case "account":
				e.Account.Eligible = false
				e.Eligibility.AccountEligible = false
				want = domain.ErrPermissionDenied
			case "count":
				e.Solves.DistinctAccepted = 4
				e.Eligibility.DistinctAccepted = 4
				want = domain.ErrPermissionDenied
			case "request":
				e.Account.Request.RequestID = uuid.NewString()
			case "policy":
				e.Lifetime = time.Minute
			case "hidden":
				if _, err := db.Exec("UPDATE quizzes SET is_hidden=true WHERE id=$1", f.quiz); err != nil {
					t.Fatal(err)
				}
				want = reviewlifecycle.ErrConflict
			case "publication":
				writer = nil
				want = reviewlifecycle.ErrInvalid
			}
			if _, err := u.AdmitQuiz(ctx, writer, a, in, e); !errors.Is(err, want) {
				t.Fatalf("%s: %v", mode, err)
			}
			if mode == "hidden" {
				if _, err := db.Exec("UPDATE quizzes SET is_hidden=false WHERE id=$1", f.quiz); err != nil {
					t.Fatal(err)
				}
			}
			checkEmpty()
		}
	})
	t.Run("expiry while waiting for author lock", func(t *testing.T) {
		lock, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer lock.Rollback()
		if _, err = lock.Exec(reviewAuthorLock, a.ID); err != nil {
			t.Fatal(err)
		}
		e := observeQuizFixture(t, db, a, in, 4500*time.Millisecond)
		done := make(chan error, 1)
		go func() { _, err := u.AdmitQuiz(ctx, w, a, in, e); done <- err }()
		// Wait on the database clock through the original expiry, inside the 2s UoW budget.
		if _, err = lock.Exec("SELECT pg_sleep_until($1::timestamptz)", e.Eligibility.ValidUntil); err != nil {
			t.Fatal(err)
		}
		if err = lock.Rollback(); err != nil {
			t.Fatal(err)
		}
		if err = <-done; !errors.Is(err, reviewlifecycle.ErrUnavailable) {
			t.Fatal(err)
		}
		checkEmpty()
	})
	t.Run("revision replaced after observations", func(t *testing.T) {
		draft := newAdmissionDraft(t, db, uuid.NewString())
		actor := community.Actor{ID: draft.author, Role: rbac.RoleUser}
		next := admissionFixtureInput(draft)
		e := observeQuizFixture(t, db, actor, next, time.Second)
		store, err := NewQuizDraftStore(db)
		if err != nil {
			t.Fatal(err)
		}
		replacement, err := reviewlifecycle.NewQuizRevision(uuid.NewString(), draft.content, 2, "dsa", "Replacement", []string{"one", "two", "three", "four"}, 2, "Explanation")
		if err != nil {
			t.Fatal(err)
		}
		if err = store.Save(ctx, actor.ID, draft.quiz, draft.revision, replacement); err != nil {
			t.Fatal(err)
		}
		if _, err = u.AdmitQuiz(ctx, w, actor, next, e); !errors.Is(err, reviewlifecycle.ErrConflict) {
			t.Fatal(err)
		}
		draft.assertCounts(t, 0, 0, "")
	})
	t.Run("one admitted command and submitted event", func(t *testing.T) {
		e := observeQuizFixture(t, db, a, in, time.Second)
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				out, err := u.AdmitQuiz(ctx, w, a, in, e)
				if err != nil || out.ID != in.ReviewID {
					t.Errorf("admit %v %v", out, err)
				}
			}()
		}
		wg.Wait()
		f.assertCounts(t, 1, 1, "precheck")
		var account, solves []byte
		var valid bool
		err := db.QueryRow(`SELECT a.auth_receipt,a.submission_receipt,
 a.observed_at=$2 AND a.valid_until=$3 AND a.observed_at<=r.submitted_at AND r.submitted_at<a.valid_until
 AND j.occurrence_id=$4 AND j.originating_request_id=$5
 FROM review_admissions a JOIN content_reviews r ON r.admission_id=a.id
 JOIN review_reservations h ON h.review_id=r.id JOIN review_publication_facts j ON j.review_id=r.id
 WHERE a.id=$1`, in.AdmissionID, e.Eligibility.ObservedAt, e.Eligibility.ValidUntil, in.CommandID, in.RequestID).Scan(&account, &solves, &valid)
		ac, _ := json.Marshal(e.Account)
		sc, _ := json.Marshal(e.Solves)
		if err != nil || !valid || string(account) != string(ac) || string(solves) != string(sc) || len(f.snapshot(t)) != 1 {
			t.Fatal("observation or submission drift", err)
		}
	})
	t.Run("precheck approval and recovery after draft cleared", func(t *testing.T) {
		if _, err := u.CompleteQuizPrecheck(ctx, w, quizPrecheckInput(f)); err != nil {
			t.Fatal(err)
		}
		svc := community.NewModeration(NewCommunityReviewLookup(db), u, w, time.Now)
		staff := community.Actor{ID: uuid.NewString(), Role: rbac.RoleModerator}
		if _, err := svc.Claim(ctx, staff, uuid.NewString(), f.review); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Decide(ctx, staff, uuid.NewString(), f.review, reviewlifecycle.Decision{ID: uuid.NewString(), Type: "approved"}); err != nil {
			t.Fatal(err)
		}
		restarted, _ := NewReviewUnitOfWork(db)
		out, found, err := restarted.FindQuizAdmission(ctx, a.ID, in)
		if err != nil || !found || out.ID != in.ReviewID {
			t.Fatal(found, err)
		}
		if out, err = restarted.AdmitQuiz(ctx, w, a, in, community.AdmissionEvidence{}); err != nil || out.ID != in.ReviewID {
			t.Fatal(err)
		}
		changed := in
		changed.RequestID = uuid.NewString()
		if _, _, err = restarted.FindQuizAdmission(ctx, a.ID, changed); !errors.Is(err, reviewlifecycle.ErrConflict) {
			t.Fatal(err)
		}
		f.assertCounts(t, 4, 4, "decided")
	})

	t.Run("author reservation ceiling across drafts", func(t *testing.T) {
		for i := 0; i < 4; i++ {
			draft := newAdmissionDraft(t, db, a.ID)
			next := admissionFixtureInput(draft)
			evidence := observeQuizFixture(t, db, a, next, time.Second)
			_, err := u.AdmitQuiz(ctx, w, a, next, evidence)
			if i < 3 {
				if err != nil {
					t.Fatal(err)
				}
				draft.assertCounts(t, 1, 1, "precheck")
			} else {
				if !errors.Is(err, reviewlifecycle.ErrLimit) {
					t.Fatal(err)
				}
				draft.assertCounts(t, 0, 0, "")
			}
		}
	})
}
