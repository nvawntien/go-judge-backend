package postgres

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"
	producer "go-judge-system/services/problem/internal/adapter/outbound/outbox"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

func quizPrecheckInput(f *publicationSQLCase) QuizPrecheckInput {
	return QuizPrecheckInput{CommandID: uuid.NewString(), AttemptID: uuid.NewString(), PrecheckID: uuid.NewString(), ActorID: f.author, AuthorID: f.author, Binding: f.binding()}
}

func TestQuizPrecheckPostgres(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	ctx := context.Background()
	p0, q0 := publicationSQLCounts(t, db)
	assertQueue := func(delta int64) {
		t.Helper()
		problems, quizzes := publicationSQLCounts(t, db)
		if problems != p0 || quizzes != q0+delta {
			t.Fatal("unexpected digest membership")
		}
	}
	f := newPublicationSQLCase(t, db)
	u, w := f.unit(t)
	in := quizPrecheckInput(f)
	if _, err := u.CompleteQuizPrecheck(ctx, w, in); !errors.Is(err, reviewlifecycle.ErrConflict) {
		t.Fatal("unadmitted", err)
	}
	f.submitCommitted(t)
	before := f.snapshot(t)
	assertQueue(0)
	t.Run("stale binding and hidden Quiz", func(t *testing.T) {
		for _, field := range []string{"review", "revision", "author", "hidden"} {
			other := in
			switch field {
			case "review":
				other.Binding.ReviewID = uuid.NewString()
			case "revision":
				other.Binding.RevisionID = uuid.NewString()
			case "author":
				other.AuthorID = uuid.NewString()
			case "hidden":
				if _, err := db.Exec("UPDATE quizzes SET is_hidden=true WHERE id=$1", f.quiz); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := u.CompleteQuizPrecheck(ctx, w, other); !errors.Is(err, reviewlifecycle.ErrConflict) {
				t.Fatal(field, err)
			}
		}
		if _, err := db.Exec("UPDATE quizzes SET is_hidden=false WHERE id=$1", f.quiz); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("second publication failure", func(t *testing.T) {
		// The same deferred uniqueness witness as the lifecycle producer test.
		_, err := u.Execute(ctx, f.commandFor("complete-precheck", f.author), func(ctx context.Context, _ outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
			tx, e := owningReviewSQLTx(ctx)
			if e != nil {
				t.Fatal(e)
			}
			_, e = tx.ExecContext(ctx, `INSERT INTO public.review_publication_facts(review_id,full_type,occurrence_id,content_id,event_id,publication_id,origin,payload) VALUES($1,$2,$3,$4,$5,$6,'unknown',$7)`, f.review, producer.Pending, uuid.NewString(), f.content, uuid.NewString(), uuid.NewString(), []byte("uncommitted collision"))
			if e != nil {
				t.Fatal(e)
			}
			return reviewlifecycle.Outcome{ID: in.PrecheckID}, completeQuizPrecheck(ctx, tx, w, in)
		})
		if !errors.Is(err, reviewlifecycle.ErrUnavailable) {
			t.Fatal(err)
		}
		f.assertCounts(t, 1, 1, "precheck")
		var exists bool
		if e := db.QueryRow("SELECT EXISTS(SELECT FROM review_prechecks WHERE review_id=$1)", f.review).Scan(&exists); e != nil || exists || !samePublicationSnapshot(before, f.snapshot(t)) {
			t.Fatal("partial result", e)
		}
		assertQueue(0)
	})
	t.Run("concurrent completion and stable evidence", func(t *testing.T) {
		var wg sync.WaitGroup
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				out, err := u.CompleteQuizPrecheck(ctx, w, in)
				if err != nil || out.ID != in.PrecheckID {
					t.Errorf("completion: %v %v", out, err)
				}
			}()
		}
		wg.Wait()
		f.assertCounts(t, 3, 2, "pending")
		assertQueue(1)
		var raw []byte
		err := db.QueryRow(`SELECT pc.authority_receipt FROM review_prechecks pc JOIN content_reviews r ON r.successful_precheck_id=pc.id
 WHERE pc.id=$1 AND pc.attempt_id=$2 AND r.id=$3 AND pc.completed_at BETWEEN r.submitted_at AND r.pending_at`, in.PrecheckID, in.AttemptID, f.review).Scan(&raw)
		want, _ := json.Marshal(community.QuizPrecheckEvidence{AttemptID: in.AttemptID, Binding: f.binding(), ValidatorRevision: reviewlifecycle.QuizValidatorRevision})
		if err != nil || string(raw) != string(want) {
			t.Fatal("unexpected structural evidence", err)
		}
		var ordered bool
		err = db.QueryRow(`SELECT array_agg(j.full_type ORDER BY o.sequence)=ARRAY[$2,$3]::text[]
 FROM review_publication_facts j JOIN outbox_facts o ON o.id=j.event_id JOIN outbox_publications p ON p.id=j.publication_id AND p.fact_id=o.id AND p.payload=j.payload
 WHERE j.review_id=$1 AND j.occurrence_id=$4`, f.review, producer.PrecheckCompleted, producer.Pending, in.PrecheckID).Scan(&ordered)
		if err != nil || !ordered {
			t.Fatal("missing ordered pair", err)
		}
	})
	t.Run("restart and attempt fencing", func(t *testing.T) {
		initial := f.snapshot(t)
		u, w := f.unit(t)
		out, err := u.CompleteQuizPrecheck(ctx, w, in)
		if err != nil || out.ID != in.PrecheckID {
			t.Fatal(err)
		}
		changed := in
		changed.AttemptID = uuid.NewString()
		if _, err = u.CompleteQuizPrecheck(ctx, w, changed); !errors.Is(err, reviewlifecycle.ErrConflict) {
			t.Fatal(err)
		}
		if !samePublicationSnapshot(initial, f.snapshot(t)) {
			t.Fatal("replay changed original publication")
		}
		foreign := newPublicationSQLCase(t, db)
		foreign.submitCommitted(t)
		other := quizPrecheckInput(foreign)
		other.AttemptID = in.AttemptID
		if _, err = u.CompleteQuizPrecheck(ctx, w, other); !errors.Is(err, reviewlifecycle.ErrConflict) {
			t.Fatal(err)
		}
		foreign.assertCounts(t, 1, 1, "precheck")
		assertQueue(1)
	})
}
