package community

import (
	"context"
	"time"

	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// QuizSubmissionInput retains the owning admission command's six stable IDs.
// Identity, eligibility and frozen content are never supplied by this input.
type QuizSubmissionInput struct {
	CommandID, RequestID, AdmissionID, ReviewID string
	QuizID, RevisionID                          string
}

// QuizAdmissions adapts the existing owning admission writer and draft lookup.
// Admit must reload and Recheck original evidence under its owning locks and
// commit the admission, reservation and existing publication atomically.
type QuizAdmissions interface {
	Find(context.Context, string, QuizSubmissionInput) (reviewlifecycle.Outcome, bool, error)
	DraftLookup(string, QuizSubmissionInput) ReviewLookup
	Admit(context.Context, Actor, QuizSubmissionInput, AdmissionEvidence) (reviewlifecycle.Outcome, error)
}

type QuizSubmission struct {
	admissions QuizAdmissions
	accounts   outbound.ReviewAccountAuthority
	solves     outbound.ReviewSolveAuthority
	policy     string
	lifetime   time.Duration
	now        func() time.Time
}

func NewQuizSubmission(admissions QuizAdmissions, accounts outbound.ReviewAccountAuthority, solves outbound.ReviewSolveAuthority, policy string, lifetime time.Duration, now func() time.Time) *QuizSubmission {
	return &QuizSubmission{admissions, accounts, solves, policy, lifetime, now}
}

// Submit resolves a committed command before observing mutable owner state.
// Observations happen outside the owning transaction. Success confirms only
// admission; structural precheck/publication remain separate owning commands.
func (u *QuizSubmission) Submit(ctx context.Context, actor Actor, in QuizSubmissionInput) (reviewlifecycle.Outcome, error) {
	fail := func(err error) (reviewlifecycle.Outcome, error) {
		return reviewlifecycle.Outcome{}, operationError(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if err := actor.validate(); err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	for _, id := range []string{in.CommandID, in.RequestID, in.AdmissionID, in.ReviewID, in.QuizID, in.RevisionID} {
		if !validID(id) {
			return fail(reviewlifecycle.ErrInvalid)
		}
	}
	if u == nil || u.admissions == nil {
		return fail(reviewlifecycle.ErrUnavailable)
	}
	result, found, err := u.admissions.Find(ctx, actor.ID, in)
	if err != nil || ctx.Err() != nil {
		return fail(err)
	}
	if found {
		if result.ID != in.ReviewID {
			return fail(reviewlifecycle.ErrUnavailable)
		}
		return result, nil
	}
	if result.ID != "" {
		return fail(reviewlifecycle.ErrUnavailable)
	}
	lookup := u.admissions.DraftLookup(actor.ID, in)
	authorities := NewEligibilityAuthorities(lookup, u.accounts, u.solves, u.lifetime, u.now)
	evidence, err := authorities.ObserveAdmission(ctx, actor, in.RequestID, in.ReviewID, u.policy)
	if err != nil {
		return fail(err)
	}
	if evidence.Eligibility.Binding.Kind != reviewlifecycle.Quiz || evidence.Eligibility.Binding.RevisionID != in.RevisionID {
		return fail(reviewlifecycle.ErrConflict)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	result, err = u.admissions.Admit(ctx, actor, in, evidence)
	if err != nil {
		return fail(err)
	}
	if ctx.Err() != nil || result.ID != in.ReviewID {
		return fail(reviewlifecycle.ErrCommitUncertain)
	}
	return result, nil
}
