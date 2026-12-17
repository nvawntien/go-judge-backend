package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/application/usecase/review"
	"go-judge-system/services/problem/internal/domain/moderationdetail"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// Uses the existing isolated lifecycle fixture. Only admission is synthetic.
func TestDecisionHistoryPostgres(t *testing.T) {
	db := reviewPublicationSQLDatabase(t)
	f, staff := claimedQuizFixture(t, db, nil)
	u, w := f.unit(t)
	commands := community.NewModeration(NewCommunityReviewLookup(db), u, w, time.Now)
	ctx := context.Background()
	comment := "Revise the second option."
	d := reviewlifecycle.Decision{ID: uuid.NewString(), Type: "changes_requested", Comment: &comment}
	if _, err := commands.Decide(ctx, staff, uuid.NewString(), f.review, d); err != nil {
		t.Fatal(err)
	}
	history := review.NewGetModerationDecision(NewModerationDetailRepository(db), review.CurrentAccess{})
	author := moderationdetail.Actor{UserID: f.author, Role: rbac.RoleUser}
	moderator := moderationdetail.Actor{UserID: staff.ID, Role: staff.Role}
	check := func(actor moderationdetail.Actor, id string, want error) {
		t.Helper()
		got, err := history.Get(ctx, actor, f.review, id)
		if !errors.Is(err, want) {
			t.Fatalf("decision read: %v", err)
		}
		if want != nil {
			if got.Comment != nil || got.Reason != nil || got.DecisionID != "" {
				t.Fatal("decision disclosed on denial")
			}
			return
		}
		if got.ContentKind != "quiz" || got.Subject != f.quiz || got.DecisionID != d.ID || got.Comment == nil || *got.Comment != comment {
			t.Fatal("wrong historical decision")
		}
	}
	check(author, d.ID, nil)
	check(moderator, d.ID, nil)
	check(moderationdetail.Actor{UserID: uuid.NewString(), Role: rbac.RoleUser}, d.ID, moderationdetail.ErrNotFound)
	check(author, uuid.NewString(), moderationdetail.ErrNotFound)
	if _, err := db.ExecContext(ctx, "UPDATE public.quizzes SET is_hidden=true WHERE id=$1", f.quiz); err != nil {
		t.Fatal(err)
	}
	check(author, d.ID, moderationdetail.ErrNotFound)
	check(moderator, d.ID, moderationdetail.ErrNotFound)
}
