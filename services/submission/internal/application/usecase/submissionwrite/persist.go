// Package submissionwrite retains the single existing official submission
// persistence path used by practice and admitted Contest submissions.
package submissionwrite

import (
	"context"
	"time"

	pkgjudge "go-judge-system/pkg/judge"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"go-judge-system/services/submission/internal/domain/entity"
)

// Persist must run inside the existing owning TransactionManager callback.
// It retains the caller's numeric submission identity and original AttemptID.
// Admission association/fencing is written by the caller in that same callback.
func Persist(ctx context.Context, submissions outbound.SubmissionRepository, attempts outbound.SubmissionAttemptRepository, publisher outbound.JudgePublisher, submission *entity.Submission, problemSlug string) error {
	if err := submissions.Create(ctx, submission); err != nil {
		return err
	}
	if attempts != nil {
		if err := attempts.Create(ctx, entity.NewSubmissionAttempt(
			submission.ID,
			submission.CurrentAttemptID,
			entity.AttemptTriggerSubmission,
			submission.UserID,
		)); err != nil {
			return err
		}
	}

	job := pkgjudge.JobMessage{
		SubmissionID:  submission.ID,
		CorrelationID: pkgjudge.CorrelationID(ctx, submission.CurrentAttemptID),
		ProblemID:     submission.ProblemID,
		ProblemSlug:   problemSlug,
		UserID:        submission.UserID,
		Language:      string(submission.Language),
		SourceCode:    submission.SourceCode,
		AttemptID:     submission.CurrentAttemptID,
		EnqueuedAt:    time.Now().UTC(),
	}

	if err := publisher.Publish(ctx, job); err != nil {
		return err
	}
	return nil
}
