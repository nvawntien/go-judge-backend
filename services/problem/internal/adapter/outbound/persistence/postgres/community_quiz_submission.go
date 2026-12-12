package postgres

import (
	"context"
	"database/sql"

	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// CommunityQuizAdmissions only maps the application command to the existing
// owning writer. It adds no SQL, authority rule, transaction or publication.
type CommunityQuizAdmissions struct {
	primary      *sql.DB
	unit         *ReviewUnitOfWork
	publications *ReviewPublicationWriter
}

var _ community.QuizAdmissions = (*CommunityQuizAdmissions)(nil)
var _ community.QuizPrechecks = (*CommunityQuizAdmissions)(nil)

func NewCommunityQuizAdmissions(primary *sql.DB) (*CommunityQuizAdmissions, error) {
	unit, err := NewReviewUnitOfWork(primary)
	if err != nil {
		return nil, err
	}
	publications, err := NewReviewPublicationWriter(primary)
	if err != nil {
		return nil, err
	}
	return &CommunityQuizAdmissions{primary, unit, publications}, nil
}

func admissionInput(in community.QuizSubmissionInput) QuizAdmissionInput {
	return QuizAdmissionInput{CommandID: in.CommandID, RequestID: in.RequestID, AdmissionID: in.AdmissionID, ReviewID: in.ReviewID, QuizID: in.QuizID, RevisionID: in.RevisionID}
}

func (s *CommunityQuizAdmissions) Find(ctx context.Context, author string, in community.QuizSubmissionInput) (reviewlifecycle.Outcome, bool, error) {
	return s.unit.FindQuizAdmission(ctx, author, admissionInput(in))
}

func (s *CommunityQuizAdmissions) DraftLookup(author string, in community.QuizSubmissionInput) community.ReviewLookup {
	return NewQuizAdmissionLookup(s.primary, author, in.QuizID, in.RevisionID, in.ReviewID)
}

func (s *CommunityQuizAdmissions) Admit(ctx context.Context, actor community.Actor, in community.QuizSubmissionInput, evidence community.AdmissionEvidence) (reviewlifecycle.Outcome, error) {
	return s.unit.AdmitQuiz(ctx, s.publications, actor, admissionInput(in), evidence)
}

func (s *CommunityQuizAdmissions) Complete(ctx context.Context, actor community.Actor, review community.Review, command community.QuizPrecheckCommand) (reviewlifecycle.Outcome, error) {
	return s.unit.CompleteQuizPrecheck(ctx, s.publications, QuizPrecheckInput{CommandID: command.CommandID, PrecheckID: command.ID, AttemptID: command.AttemptID, ActorID: actor.ID, AuthorID: review.AuthorID, Binding: review.Binding})
}
