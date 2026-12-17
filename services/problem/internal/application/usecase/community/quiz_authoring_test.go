package community

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type draftSaveFunc func(context.Context, string, string, string, reviewlifecycle.QuizRevision) error

func (f draftSaveFunc) SaveAuthorized(ctx context.Context, author, quiz, expected string, revision reviewlifecycle.QuizRevision, check func() error) error {
	if err := check(); err != nil {
		return err
	}
	return f(ctx, author, quiz, expected, revision)
}

type precheckFunc func(context.Context, Actor, Review, QuizPrecheckCommand) (reviewlifecycle.Outcome, error)

func (f precheckFunc) Complete(ctx context.Context, actor Actor, review Review, command QuizPrecheckCommand) (reviewlifecycle.Outcome, error) {
	return f(ctx, actor, review, command)
}

func TestQuizAuthoringSaveUsesImmutableDraftAndVerifiedAuthor(t *testing.T) {
	actor, in, _, _, _, _ := submissionFixture(t)
	draft := QuizDraftInput{QuizID: in.QuizID, ContentID: uuid.NewString(), RevisionID: in.RevisionID, RevisionNumber: 1, Question: "  Question  ", Options: []string{"A", "B", "C", "D"}, CorrectOption: 2, Explanation: "PRIVATE explanation"}
	saves := 0
	store := draftSaveFunc(func(_ context.Context, author, quiz, expected string, revision reviewlifecycle.QuizRevision) error {
		saves++
		if author != actor.ID || quiz != in.QuizID || expected != "" || revision.Question() != "Question" || revision.ContentID() != draft.ContentID || revision.CorrectOption() != 2 {
			t.Fatal("canonical draft or verified author lost")
		}
		return nil
	})
	u := NewQuizAuthoring(store, nil, nil, nil)
	result, err := u.SaveDraft(context.Background(), actor, draft)
	if err != nil || result.QuizID != in.QuizID || result.RevisionID != in.RevisionID || saves != 1 {
		t.Fatal(result, err)
	}
	draft.CorrectOption = 0
	if _, err = u.SaveDraft(context.Background(), actor, draft); !errors.Is(err, reviewlifecycle.ErrInvalid) || saves != 1 {
		t.Fatal("invalid payload reached store", err)
	}
}

func TestQuizAuthoringWaitsForPrecheckAndRetriesWithoutNewAdmission(t *testing.T) {
	actor, in, store, accounts, solves, now := submissionFixture(t)
	command := QuizPrecheckCommand{CommandID: uuid.NewString(), ID: uuid.NewString(), AttemptID: uuid.NewString()}
	submission := NewQuizSubmission(store, accounts, solves, "community-eligibility-v1", 5*time.Second, func() time.Time { return now })
	if _, err := NewQuizAuthoring(nil, submission, nil, store.lookup).SubmitReview(context.Background(), actor, in, command); !errors.Is(err, reviewlifecycle.ErrUnavailable) || store.finds != 0 {
		t.Fatal("missing precheck admitted content", err)
	}
	calls := 0
	precheck := precheckFunc(func(_ context.Context, a Actor, got Review, ids QuizPrecheckCommand) (reviewlifecycle.Outcome, error) {
		calls++
		canonical := store.lookup.(*lookupDouble).review
		if !store.committed || a != actor || got != canonical || ids != command {
			t.Fatal("precheck before admission or changed input")
		}
		if calls == 1 {
			return reviewlifecycle.Outcome{}, reviewlifecycle.ErrCommitUncertain
		}
		return reviewlifecycle.Outcome{ID: command.ID}, nil
	})
	u := NewQuizAuthoring(nil, submission, precheck, store.lookup)
	result, err := u.SubmitReview(context.Background(), actor, in, command)
	if !errors.Is(err, reviewlifecycle.ErrCommitUncertain) || result.ID != "" {
		t.Fatal("precheck uncertainty became success", result, err)
	}
	submission.accounts, submission.solves = nil, nil
	result, err = u.SubmitReview(context.Background(), actor, in, command)
	if err != nil || result.ID != in.ReviewID || store.writes != 1 || store.previews != 1 || calls != 2 {
		t.Fatal("retry replaced admission or did not complete precheck", result, err)
	}
	command.CommandID = in.CommandID
	if _, err = u.SubmitReview(context.Background(), actor, in, command); !errors.Is(err, reviewlifecycle.ErrInvalid) || store.finds != 2 {
		t.Fatal("same submit/precheck command accepted", err)
	}
}

func TestQuizAuthoringCanceledDraftCommitReturnsNoSuccess(t *testing.T) {
	actor, in, _, _, _, _ := submissionFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	u := NewQuizAuthoring(draftSaveFunc(func(context.Context, string, string, string, reviewlifecycle.QuizRevision) error {
		cancel()
		return nil
	}), nil, nil, nil)
	result, err := u.SaveDraft(ctx, actor, QuizDraftInput{QuizID: in.QuizID, ContentID: uuid.NewString(), RevisionID: in.RevisionID, RevisionNumber: 1, Question: "Question", Options: []string{"A", "B", "C", "D"}, CorrectOption: 1, Explanation: "Explanation"})
	if !errors.Is(err, reviewlifecycle.ErrCommitUncertain) || result != (QuizDraftResult{}) {
		t.Fatal("canceled commit reported success", result, err)
	}
}

func TestQuizAuthoringApplicationRequiresCanonicalPrecheckAuthority(t *testing.T) {
	for _, mode := range []string{"foreign author", "changed revision", "changed quiz", "wrong kind", "wrong review", "lookup error", "lookup canceled"} {
		t.Run(mode, func(t *testing.T) {
			actor, in, store, _, _, _ := submissionFixture(t)
			store.committed = true // Existing admission replay, no new authority RPC.
			current := store.lookup.(*lookupDouble).review
			lookup := &lookupDouble{review: current}
			want := reviewlifecycle.ErrConflict
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var read ReviewLookup = lookup
			switch mode {
			case "foreign author":
				lookup.review.AuthorID = uuid.NewString()
				want = domain.ErrPermissionDenied
			case "changed revision":
				lookup.review.Binding.RevisionID = uuid.NewString()
			case "changed quiz":
				lookup.review.Subject = uuid.NewString()
			case "wrong kind":
				_, problem, _, _, _ := fixture(reviewlifecycle.Problem)
				lookup.review.Binding = problem.review.Binding
				lookup.review.Binding.ReviewID = in.ReviewID
			case "wrong review":
				lookup.review.Binding.ReviewID = uuid.NewString()
				want = reviewlifecycle.ErrUnavailable
			case "lookup error":
				lookup.err = errors.New("PRIVATE DATABASE DETAILS")
				want = reviewlifecycle.ErrUnavailable
			case "lookup canceled":
				read = authoringLookupFunc(func(context.Context, string) (Review, error) {
					cancel()
					return current, nil
				})
				want = context.Canceled
			}
			writes := 0
			precheck := precheckFunc(func(context.Context, Actor, Review, QuizPrecheckCommand) (reviewlifecycle.Outcome, error) {
				writes++
				return reviewlifecycle.Outcome{}, nil
			})
			submission := NewQuizSubmission(store, nil, nil, "", 0, nil)
			u := NewQuizAuthoring(nil, submission, precheck, read)
			got, err := u.SubmitReview(ctx, actor, in, QuizPrecheckCommand{CommandID: uuid.NewString(), ID: uuid.NewString(), AttemptID: uuid.NewString()})
			if !errors.Is(err, want) || got.ID != "" || writes != 0 || store.previews != 0 {
				t.Fatal("application policy delegated or bypassed", got, err, writes)
			}
		})
	}
}

type authoringLookupFunc func(context.Context, string) (Review, error)

func (f authoringLookupFunc) Get(ctx context.Context, id string) (Review, error) {
	return f(ctx, id)
}

func TestPremiumDraftChecksVerifiedActorBeforeWriting(t *testing.T) {
	actor, in, _, _, _, _ := submissionFixture(t)
	actor.Role = rbac.RoleUser
	track := contenttrack.BeyondLeetcode
	draft := QuizDraftInput{Track: &track, QuizID: in.QuizID, ContentID: uuid.NewString(), RevisionID: uuid.NewString(), RevisionNumber: 1, Question: "Question", Options: []string{"A", "B", "C", "D"}, CorrectOption: 1, Explanation: "Explanation"}
	writes := 0
	u := NewQuizAuthoring(draftSaveFunc(func(_ context.Context, author, quiz, expected string, r reviewlifecycle.QuizRevision) error {
		if author != actor.ID || r.Track() != contenttrack.BeyondLeetcode {
			t.Fatal("lost immutable classification")
		}
		writes++
		return nil
	}), nil, nil, nil)
	for _, term := range []time.Time{{}, time.Now().Add(-time.Second)} {
		actor.PremiumUntil = term
		if _, err := u.SaveDraft(t.Context(), actor, draft); !errors.Is(err, domain.ErrPermissionDenied) || writes != 0 {
			t.Fatal("denied draft reached writer", err)
		}
	}
	actor.PremiumUntil = time.Now().Add(time.Hour)
	if _, err := u.SaveDraft(t.Context(), actor, draft); err != nil || writes != 1 {
		t.Fatal(err)
	}
	actor.PremiumUntil = time.Time{}
	actor.Role = rbac.RoleModerator
	if _, err := u.SaveDraft(t.Context(), actor, draft); err != nil || writes != 2 {
		t.Fatal(err)
	}
}
