package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// Uses only the existing opt-in disposable fixture. Synthetic admission and
// precheck receipts establish no external authority. This new group is not part
// of any historical execution grant or frozen acceptance manifest.
func TestReviewSupersedePostgres(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	for _, state := range []string{"precheck", "pending", "claimed"} {
		t.Run(state, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			baseProblems, baseQuizzes := publicationSQLCounts(t, db)
			f := newPublicationSQLCase(t, db)
			u, w := f.submitCommitted(t)
			if state != "precheck" {
				command := f.commandFor("complete-precheck", f.author)
				if _, err := u.Execute(ctx, command, func(ctx context.Context, _ outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
					return f.precheck(ctx, w, uuid.NewString(), false)
				}); err != nil {
					t.Fatal("synthetic precheck setup failed")
				}
			}
			if state == "claimed" {
				command := f.commandFor("claim", uuid.NewString())
				if _, err := u.Execute(ctx, command, func(ctx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
					return reviewlifecycle.Outcome{ID: f.review}, tx.Claim(ctx, f.binding())
				}); err != nil {
					t.Fatal("synthetic claim setup failed")
				}
			}
			retained := func() string {
				t.Helper()
				var value string
				err := db.QueryRowContext(ctx, `SELECT jsonb_build_array(to_jsonb(r)-'state',to_jsonb(c),to_jsonb(v),to_jsonb(q))::text
 FROM public.content_reviews r JOIN public.review_contents c ON c.id=r.content_id
 JOIN public.content_revisions v ON v.id=r.revision_id
 JOIN public.quiz_revisions q ON q.revision_id=v.id WHERE r.id=$1`, f.review).Scan(&value)
				if err != nil {
					t.Fatal("retained history unavailable")
				}
				return value
			}
			beforeHistory, beforePublications := retained(), f.snapshot(t)
			command := f.commandFor("supersede", f.author)
			calls := 0
			work := func(ctx context.Context, tx outbound.ReviewTransaction) (reviewlifecycle.Outcome, error) {
				calls++
				return reviewlifecycle.Outcome{ID: f.review}, tx.Supersede(ctx, f.binding())
			}
			for i := 0; i < 2; i++ {
				if got, err := u.Execute(ctx, command, work); err != nil || got.ID != f.review {
					t.Fatal("supersession or immutable replay failed")
				}
			}
			var reservations, decisions int
			var actualState string
			if err := db.QueryRowContext(ctx, `SELECT state,
 (SELECT count(*) FROM public.review_reservations WHERE review_id=$1),
 (SELECT count(*) FROM public.review_decisions WHERE review_id=$1)
 FROM public.content_reviews WHERE id=$1`, f.review).Scan(&actualState, &reservations, &decisions); err != nil {
				t.Fatal("retired cycle unavailable")
			}
			problems, quizzes := publicationSQLCounts(t, db)
			if calls != 1 || actualState != "superseded" || reservations != 0 || decisions != 0 || problems != baseProblems || quizzes != baseQuizzes {
				t.Fatal("retirement, reservation release or queue exclusion failed")
			}
			if retained() != beforeHistory || !samePublicationSnapshot(beforePublications, f.snapshot(t)) {
				t.Fatal("supersession changed immutable inputs, claim evidence, pointers or publications")
			}
			// A different logical command cannot retire an already terminal cycle.
			command = f.commandFor("supersede", f.author)
			if _, err := u.Execute(ctx, command, work); err != reviewlifecycle.ErrConflict {
				t.Fatal("terminal review accepted a new supersession")
			}
		})
	}
}
