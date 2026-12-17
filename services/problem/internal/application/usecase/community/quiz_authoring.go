package community

import (
	"context"
	"go-judge-system/pkg/contenttrack"
	"time"

	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type QuizDraftInput struct {
	Track                                             *contenttrack.Track
	QuizID, ContentID, RevisionID, ExpectedRevisionID string
	RevisionNumber                                    int64
	Question, Explanation                             string
	Options                                           []string
	CorrectOption                                     int
}

type QuizDraftResult struct{ QuizID, RevisionID string }

type QuizPrecheckCommand struct{ CommandID, ID, AttemptID string }

type QuizPrechecks interface {
	Complete(context.Context, Actor, Review, QuizPrecheckCommand) (reviewlifecycle.Outcome, error)
}

// QuizAuthoring composes the existing draft, admission and structural precheck
// operations. Each owning writer retains its existing transaction boundary.
type QuizAuthoring struct {
	drafts      outbound.QuizDraftStore
	submissions *QuizSubmission
	prechecks   QuizPrechecks
	lookup      ReviewLookup
}

func NewQuizAuthoring(drafts outbound.QuizDraftStore, submissions *QuizSubmission, prechecks QuizPrechecks, lookup ReviewLookup) *QuizAuthoring {
	return &QuizAuthoring{drafts, submissions, prechecks, lookup}
}

func (u *QuizAuthoring) SaveDraft(ctx context.Context, actor Actor, in QuizDraftInput) (QuizDraftResult, error) {
	if err := ctx.Err(); err != nil {
		return QuizDraftResult{}, err
	}
	if err := actor.validate(); err != nil {
		return QuizDraftResult{}, err
	}
	if !validID(in.QuizID) || (in.ExpectedRevisionID != "" && !validID(in.ExpectedRevisionID)) {
		return QuizDraftResult{}, reviewlifecycle.ErrInvalid
	}
	track := contenttrack.DSA
	if in.Track != nil {
		track = *in.Track
	}
	if !track.Valid() {
		return QuizDraftResult{}, reviewlifecycle.ErrInvalid
	}
	authorize := func() error {
		if contenttrack.TrackAccess(track, actor.Role, actor.PremiumUntil, time.Now()) != contenttrack.Full {
			return domain.ErrPermissionDenied
		}
		return nil
	}
	if err := authorize(); err != nil {
		return QuizDraftResult{}, err
	}
	revision, err := reviewlifecycle.NewQuizRevision(in.RevisionID, in.ContentID, in.RevisionNumber, string(track), in.Question, in.Options, in.CorrectOption, in.Explanation)
	if err != nil {
		return QuizDraftResult{}, err
	}
	if u == nil || u.drafts == nil {
		return QuizDraftResult{}, reviewlifecycle.ErrUnavailable
	}
	if err = u.drafts.SaveAuthorized(ctx, actor.ID, in.QuizID, in.ExpectedRevisionID, revision, authorize); err != nil {
		return QuizDraftResult{}, operationError(ctx, err)
	}
	if ctx.Err() != nil {
		return QuizDraftResult{}, reviewlifecycle.ErrCommitUncertain
	}
	return QuizDraftResult{QuizID: in.QuizID, RevisionID: revision.ID()}, nil
}

// SubmitReview returns a review reference only after admission AND the real
// structural precheck commit. Retain both commands and all IDs on retries.
func (u *QuizAuthoring) SubmitReview(ctx context.Context, actor Actor, in QuizSubmissionInput, precheck QuizPrecheckCommand) (reviewlifecycle.Outcome, error) {
	if err := ctx.Err(); err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	if err := actor.validate(); err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	if !validID(precheck.CommandID) || !validID(precheck.ID) || !validID(precheck.AttemptID) || precheck.CommandID == in.CommandID {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrInvalid
	}
	if u == nil || u.submissions == nil || u.prechecks == nil || u.lookup == nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
	}
	admitted, err := u.submissions.Submit(ctx, actor, in)
	if err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	if ctx.Err() != nil {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrCommitUncertain
	}
	review, err := u.lookup.Get(ctx, in.ReviewID)
	if err != nil || ctx.Err() != nil {
		return reviewlifecycle.Outcome{}, operationError(ctx, err)
	}
	if review.Binding.Validate() != nil || review.Binding.ReviewID != in.ReviewID || !validID(review.AuthorID) {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrUnavailable
	}
	if review.AuthorID != actor.ID || contenttrack.TrackAccess(review.Track, actor.Role, actor.PremiumUntil, time.Now()) != contenttrack.Full {
		return reviewlifecycle.Outcome{}, domain.ErrPermissionDenied
	}
	if review.Subject != in.QuizID || review.Binding.Kind != reviewlifecycle.Quiz || review.Binding.RevisionID != in.RevisionID {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrConflict
	}
	result, err := u.prechecks.Complete(ctx, actor, review, precheck)
	if err != nil {
		return reviewlifecycle.Outcome{}, operationError(ctx, err)
	}
	if ctx.Err() != nil || result.ID != precheck.ID {
		return reviewlifecycle.Outcome{}, reviewlifecycle.ErrCommitUncertain
	}
	return admitted, nil
}
