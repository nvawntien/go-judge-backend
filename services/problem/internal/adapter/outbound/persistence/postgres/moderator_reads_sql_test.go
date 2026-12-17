package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// Source acceptance preparation for a separately authorized owning PostgreSQL
// run. The existing helper provisions nothing and requires an isolated fixture.
// observeQuizFixture supplies bound SYNTHETIC account/solve observations: this
// proves neither genuine Auth/Submission authority nor an authenticated E2E flow.
// All lifecycle writes below use the existing production adapters/application;
// no immutable fixture rows, schema, grants or sealed witness inputs are edited.
func TestModeratorReadLifecyclePostgres(t *testing.T) {
	ctx := context.Background()
	decision := reviewlifecycle.Decision{ID: uuid.NewString(), Type: "approved"}

	t.Run("actor authorization precedes storage", func(t *testing.T) {
		// Absent dependencies make any attempt to reach storage fail. These
		// assertions run even when the separately gated SQL portion is skipped.
		reads := community.NewModeratorReads(nil)
		commands := community.NewModeration(nil, nil, nil, time.Now)
		for _, tc := range []struct {
			name  string
			actor community.Actor
			want  error
		}{
			{"anonymous", community.Actor{}, domain.ErrActorUnauthenticated},
			{"user", community.Actor{ID: uuid.NewString(), Role: rbac.RoleUser}, domain.ErrPermissionDenied},
		} {
			t.Run(tc.name, func(t *testing.T) {
				id := uuid.NewString()
				if _, err := reads.Queue(ctx, tc.actor, 20, ""); !errors.Is(err, tc.want) {
					t.Fatalf("queue authorization: %v", err)
				}
				if _, err := reads.Detail(ctx, tc.actor, id); !errors.Is(err, tc.want) {
					t.Fatalf("detail authorization: %v", err)
				}
				if _, err := commands.Claim(ctx, tc.actor, uuid.NewString(), id); !errors.Is(err, tc.want) {
					t.Fatalf("claim authorization: %v", err)
				}
				if _, err := commands.Decide(ctx, tc.actor, uuid.NewString(), id, decision); !errors.Is(err, tc.want) {
					t.Fatalf("decision authorization: %v", err)
				}
			})
		}
	})

	db := reviewPublicationSQLDatabase(t)
	f := newAdmissionDraft(t, db, uuid.NewString())
	u, w := f.unit(t)
	author := community.Actor{ID: f.author, Role: rbac.RoleUser}
	staff := [2]community.Actor{
		{ID: uuid.NewString(), Role: rbac.RoleModerator},
		{ID: uuid.NewString(), Role: rbac.RoleModerator},
	}
	reads := community.NewModeratorReads(NewModeratorReadStore(db))
	commands := community.NewModeration(NewCommunityReviewLookup(db), u, w, time.Now)

	// Replace the initial draft through Save before submission. Distinct option
	// values/order, a non-default answer and Unicode catch lossy reconstruction.
	draft, err := NewQuizDraftStore(db)
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := reviewlifecycle.NewQuizRevision(uuid.NewString(), f.content, 2, "dsa",
		"Which invariant holds? → frozen revision", []string{"first: α", "second: β", "third: γ", "fourth: δ"},
		4, "Only δ holds.\nPreserve this explanation exactly.")
	if err != nil {
		t.Fatal(err)
	}
	if err = draft.Save(ctx, f.author, f.quiz, f.revision, frozen); err != nil {
		t.Fatal(err)
	}
	f.revision = frozen.ID()
	in := admissionFixtureInput(f)
	if out, err := u.AdmitQuiz(ctx, w, author, in, observeQuizFixture(t, db, author, in, time.Second)); err != nil || out.ID != f.review {
		t.Fatalf("production admission: outcome=%v error=%v", out, err)
	}
	if _, err = u.CompleteQuizPrecheck(ctx, w, quizPrecheckInput(f)); err != nil {
		t.Fatalf("production structural precheck: %v", err)
	}

	assertFrozen := func(actor community.Actor, state reviewlifecycle.State, claim string, canClaim, canDecide bool) {
		t.Helper()
		got, err := reads.Detail(ctx, actor, f.review)
		if err != nil {
			t.Fatal(err)
		}
		r := got.Review
		if r.ReviewID != f.review || r.ContentID != f.content || r.RevisionID != frozen.ID() || r.QuizID != f.quiz ||
			r.Kind != reviewlifecycle.Quiz || r.State != state || r.PendingAt.IsZero() ||
			r.ClaimStatus != claim || r.CanClaim != canClaim || r.CanDecide != canDecide || got.DecisionID != nil {
			t.Fatalf("unexpected detail metadata: %+v", r)
		}
		if got.Quiz == nil || got.Quiz.Question != frozen.Question() || got.Quiz.Options != frozen.Options() ||
			got.Quiz.CorrectOption != frozen.CorrectOption() || got.Quiz.Explanation != frozen.Explanation() {
			t.Fatal("frozen submitted question/options/correct answer/explanation changed")
		}
	}
	// The fixture may retain unrelated rows. Traverse the real cursor rather
	// than assuming this review is the first/only queue entry or clearing data.
	queueReview := func(actor community.Actor) *community.ModeratorReviewSummary {
		t.Helper()
		cursor := ""
		for {
			page, err := reads.Queue(ctx, actor, 100, cursor)
			if err != nil {
				t.Fatal(err)
			}
			for _, item := range page.Items {
				if item.ReviewID == f.review {
					return &item
				}
			}
			if page.NextCursor == nil {
				return nil
			}
			if *page.NextCursor == cursor {
				t.Fatal("queue cursor did not advance")
			}
			cursor = *page.NextCursor
		}
	}
	assertFrozen(staff[0], reviewlifecycle.Pending, "unclaimed", true, false)
	// A contributor cannot replace a live submitted revision after inspecting
	// the Pending queue. Exercise the existing writer rather than editing rows.
	replacement, err := reviewlifecycle.NewQuizRevision(uuid.NewString(), f.content, 3, "dsa",
		"A changed draft must not replace frozen content", []string{"new one", "new two", "new three", "new four"}, 1, "Changed explanation")
	if err != nil {
		t.Fatal(err)
	}
	if err = draft.Save(ctx, f.author, f.quiz, frozen.ID(), replacement); !errors.Is(err, reviewlifecycle.ErrConflict) {
		t.Fatalf("live submitted revision replacement must conflict: %v", err)
	}
	assertFrozen(staff[0], reviewlifecycle.Pending, "unclaimed", true, false)
	if got := queueReview(staff[0]); got == nil || got.State != reviewlifecycle.Pending || got.ClaimStatus != "unclaimed" || !got.CanClaim || got.CanDecide {
		t.Fatalf("pending queue projection: %+v", got)
	}
	before := f.snapshot(t)
	if _, err = reads.Detail(ctx, author, f.review); !errors.Is(err, domain.ErrPermissionDenied) {
		t.Fatalf("author may not inspect Moderator detail: %v", err)
	}
	if _, err = reads.Queue(ctx, author, 20, ""); !errors.Is(err, domain.ErrPermissionDenied) {
		t.Fatalf("author may not read Moderator queue: %v", err)
	}
	if _, err = commands.Claim(ctx, author, uuid.NewString(), f.review); !errors.Is(err, domain.ErrPermissionDenied) {
		t.Fatalf("author may not claim: %v", err)
	}
	if _, err = commands.Decide(ctx, author, uuid.NewString(), f.review, decision); !errors.Is(err, domain.ErrPermissionDenied) {
		t.Fatalf("author may not decide: %v", err)
	}
	if _, err = commands.Decide(ctx, staff[0], uuid.NewString(), f.review, decision); !errors.Is(err, reviewlifecycle.ErrConflict) {
		t.Fatalf("unclaimed Pending decision must conflict: %v", err)
	}
	if !samePublicationSnapshot(before, f.snapshot(t)) {
		t.Fatal("reads or denied commands changed publications")
	}

	type claimResult struct {
		index int
		out   reviewlifecycle.Outcome
		err   error
	}
	start := make(chan struct{})
	results := make(chan claimResult, 2)
	claimIDs := [2]string{uuid.NewString(), uuid.NewString()}
	for i := range staff {
		go func(i int) {
			<-start
			out, err := commands.Claim(ctx, staff[i], claimIDs[i], f.review)
			results <- claimResult{i, out, err}
		}(i)
	}
	close(start)
	winner, successes, conflicts := -1, 0, 0
	for range staff {
		result := <-results
		switch {
		case result.err == nil && result.out.ID == f.review:
			winner = result.index
			successes++
		case errors.Is(result.err, reviewlifecycle.ErrConflict):
			conflicts++
		default:
			t.Errorf("claim %d: outcome=%v error=%v", result.index, result.out, result.err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("concurrent claims: successes=%d conflicts=%d; want exactly one each", successes, conflicts)
	}
	loser := 1 - winner
	assertFrozen(staff[winner], reviewlifecycle.Claimed, "mine", false, true)
	assertFrozen(staff[loser], reviewlifecycle.Claimed, "other", false, false)
	for i, actor := range staff {
		got := queueReview(actor)
		want := "other"
		if i == winner {
			want = "mine"
		}
		if got == nil || got.State != reviewlifecycle.Claimed || got.ClaimStatus != want || got.CanClaim || got.CanDecide != (i == winner) {
			t.Fatalf("claimed queue projection: %+v", got)
		}
	}
	if _, err = commands.Decide(ctx, staff[loser], uuid.NewString(), f.review, decision); !errors.Is(err, reviewlifecycle.ErrConflict) {
		t.Fatalf("losing claimant's stale decision must conflict: %v", err)
	}
	assertFrozen(staff[winner], reviewlifecycle.Claimed, "mine", false, true)
	if out, err := commands.Claim(ctx, staff[winner], claimIDs[winner], f.review); err != nil || out.ID != f.review {
		t.Fatalf("original claim retry: outcome=%v error=%v", out, err)
	}
	commandID := uuid.NewString()
	if out, err := commands.Decide(ctx, staff[winner], commandID, f.review, decision); err != nil || out.ID != decision.ID {
		t.Fatalf("owning decision: outcome=%v error=%v", out, err)
	}
	f.assertCounts(t, 4, 4, "decided")
	terminalPublications := f.snapshot(t)
	var originalTime time.Time
	if err = db.QueryRowContext(ctx, `SELECT decided_at FROM public.review_decisions WHERE id=$1 AND review_id=$2`, decision.ID, f.review).Scan(&originalTime); err != nil {
		t.Fatal(err)
	}
	// Reconstruct both consumers to exercise primary recovery, not object state.
	u, w = f.unit(t)
	commands = community.NewModeration(NewCommunityReviewLookup(db), u, w, time.Now)
	reads = community.NewModeratorReads(NewModeratorReadStore(db))
	for range 2 {
		if out, err := commands.Decide(ctx, staff[winner], commandID, f.review, decision); err != nil || out.ID != decision.ID {
			t.Fatalf("terminal original decision retry: outcome=%v error=%v", out, err)
		}
	}
	for _, actor := range staff {
		got, err := reads.Detail(ctx, actor, f.review)
		if err != nil || got.Review.State != reviewlifecycle.Decided || got.Quiz != nil ||
			got.DecisionID == nil || *got.DecisionID != decision.ID || got.Review.CanClaim || got.Review.CanDecide {
			t.Fatalf("terminal original receipt without Quiz: detail=%+v error=%v", got, err)
		}
		if queueReview(actor) != nil {
			t.Fatal("terminal review remains in Moderator queue")
		}
		changed := reviewlifecycle.Decision{ID: uuid.NewString(), Type: "approved"}
		if _, err = commands.Decide(ctx, actor, uuid.NewString(), f.review, changed); !errors.Is(err, reviewlifecycle.ErrConflict) {
			t.Fatalf("changed-state decision must conflict: %v", err)
		}
		if _, err = commands.Claim(ctx, actor, uuid.NewString(), f.review); !errors.Is(err, reviewlifecycle.ErrConflict) {
			t.Fatalf("terminal new claim must conflict: %v", err)
		}
	}
	changed := decision
	changed.ID = uuid.NewString()
	if _, err = commands.Decide(ctx, staff[winner], commandID, f.review, changed); !errors.Is(err, reviewlifecycle.ErrConflict) {
		t.Fatalf("same command with changed decision must conflict: %v", err)
	}
	var finalTime time.Time
	if err = db.QueryRowContext(ctx, `SELECT decided_at FROM public.review_decisions WHERE id=$1 AND review_id=$2`, decision.ID, f.review).Scan(&finalTime); err != nil {
		t.Fatal(err)
	}
	f.assertCounts(t, 4, 4, "decided")
	if !finalTime.Equal(originalTime) || !samePublicationSnapshot(terminalPublications, f.snapshot(t)) {
		t.Fatal("retry or stale commands changed original decision time/publication identities")
	}
}
