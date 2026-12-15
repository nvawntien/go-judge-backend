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
type QuizAdmissions = Admissions[QuizSubmissionInput]

// CodingSubmissionInput uses the author's immutable review content identity.
// The dataset, source and attempt are always derived from the owning revision.
type CodingSubmissionInput struct {
	CommandID, RequestID, AdmissionID, ReviewID string
	ContentID, RevisionID                       string
}

type submissionInput interface {
	QuizSubmissionInput | CodingSubmissionInput
	identity() submissionIdentity
}

type submissionIdentity struct {
	command, request, admission, review, subject, revision string
	kind                                                   reviewlifecycle.Kind
}

func (v QuizSubmissionInput) identity() submissionIdentity {
	return submissionIdentity{v.CommandID, v.RequestID, v.AdmissionID, v.ReviewID, v.QuizID, v.RevisionID, reviewlifecycle.Quiz}
}

func (v CodingSubmissionInput) identity() submissionIdentity {
	return submissionIdentity{v.CommandID, v.RequestID, v.AdmissionID, v.ReviewID, v.ContentID, v.RevisionID, reviewlifecycle.Problem}
}

type CodingAdmissions = Admissions[CodingSubmissionInput]
type Admissions[T submissionInput] interface {
	Find(context.Context, string, T) (reviewlifecycle.Outcome, bool, error)
	DraftLookup(string, T) ReviewLookup
	Admit(context.Context, Actor, T, AdmissionEvidence) (reviewlifecycle.Outcome, error)
}

type QuizSubmission = Submission[QuizSubmissionInput]
type CodingSubmission = Submission[CodingSubmissionInput]

type Submission[T submissionInput] struct {
	admissions Admissions[T]
	accounts   outbound.ReviewAccountAuthority
	solves     outbound.ReviewSolveAuthority
	policy     string
	lifetime   time.Duration
	now        func() time.Time
}

func NewQuizSubmission(admissions QuizAdmissions, accounts outbound.ReviewAccountAuthority, solves outbound.ReviewSolveAuthority, policy string, lifetime time.Duration, now func() time.Time) *QuizSubmission {
	return &QuizSubmission{admissions, accounts, solves, policy, lifetime, now}
}

func NewCodingSubmission(admissions CodingAdmissions, accounts outbound.ReviewAccountAuthority, solves outbound.ReviewSolveAuthority, policy string, lifetime time.Duration, now func() time.Time) *CodingSubmission {
	return &CodingSubmission{admissions, accounts, solves, policy, lifetime, now}
}

// Submit resolves a committed command before observing mutable owner state.
// Observations happen outside the owning transaction. Success confirms only
// admission; structural precheck/publication remain separate owning commands.
func (u *Submission[T]) Submit(ctx context.Context, actor Actor, in T) (reviewlifecycle.Outcome, error) {
	fail := func(err error) (reviewlifecycle.Outcome, error) {
		return reviewlifecycle.Outcome{}, operationError(ctx, err)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	if err := actor.validate(); err != nil {
		return reviewlifecycle.Outcome{}, err
	}
	ids := in.identity()
	for _, id := range []string{ids.command, ids.request, ids.admission, ids.review, ids.subject, ids.revision} {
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
		if result.ID != ids.review {
			return fail(reviewlifecycle.ErrUnavailable)
		}
		return result, nil
	}
	if result.ID != "" {
		return fail(reviewlifecycle.ErrUnavailable)
	}
	lookup := u.admissions.DraftLookup(actor.ID, in)
	authorities := NewEligibilityAuthorities(lookup, u.accounts, u.solves, u.lifetime, u.now)
	evidence, err := authorities.ObserveAdmission(ctx, actor, ids.request, ids.review, u.policy)
	if err != nil {
		return fail(err)
	}
	if evidence.Eligibility.Binding.Kind != ids.kind || evidence.Eligibility.Binding.RevisionID != ids.revision || (ids.kind == reviewlifecycle.Problem && evidence.Eligibility.Binding.ContentID != ids.subject) {
		return fail(reviewlifecycle.ErrConflict)
	}
	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	result, err = u.admissions.Admit(ctx, actor, in, evidence)
	if err != nil {
		return fail(err)
	}
	if ctx.Err() != nil || result.ID != ids.review {
		return fail(reviewlifecycle.ErrCommitUncertain)
	}
	return result, nil
}
