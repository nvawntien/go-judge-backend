package postgres

import (
	"context"

	judge "go-judge-system/pkg/judge"
	"go-judge-system/services/submission/internal/application/port/outbound"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
	"gorm.io/gorm"
)

type judgeJobClassifier struct{ primary *gorm.DB }

// NewJudgeJobClassifier requires the owning write-primary and the SAME
// TransactionManager context as submission/attempt creation and publication.
func NewJudgeJobClassifier(primary *gorm.DB) outbound.JudgeJobClassifier {
	return &judgeJobClassifier{primary: primary}
}

type judgePriorityRow struct {
	HasOperation       bool
	Operation          contestOperationDAO `gorm:"embedded"`
	StoredSubmissionID int64
	StoredProblemID    int64
	StoredUserID       string
	StoredLanguage     string
	StoredSource       string
	CurrentAttemptID   string
	CurrentRevision    *int64
	CurrentTrigger     string
	OriginalRevision   *int64
	OriginalTrigger    *string
}

// Do not filter operation state/binding in the JOIN: a corrupt, foreign or
// incomplete operation must be visible and rejected rather than look like practice.
// Each operation lookup is backed by its existing unique identity index.
const judgePrioritySQL = `SELECT o.*,o.operation_id IS NOT NULL AS has_operation,s.id AS stored_submission_id,
 s.problem_id AS stored_problem_id,s.user_id AS stored_user_id,
 s.language AS stored_language,s.source_code AS stored_source,s.current_attempt_id,
 a.id AS current_revision,a.trigger_type AS current_trigger,
 oa.id AS original_revision,oa.trigger_type AS original_trigger
 FROM submissions s
 LEFT JOIN contest_submission_operations o ON o.submission_id=s.id OR o.attempt_id=?::uuid
 LEFT JOIN submission_attempts a ON a.submission_id=s.id AND a.attempt_id=s.current_attempt_id
 LEFT JOIN submission_attempts oa ON oa.submission_id=s.id AND oa.attempt_id=o.attempt_id::text
 WHERE s.id=?`

func (r *judgeJobClassifier) IsContestJob(ctx context.Context, job judge.JobMessage) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	tx, ok := ctx.Value(txKey{}).(*gorm.DB)
	if !ok || tx == nil || job.SubmissionID <= 0 || job.ProblemID <= 0 || !op.CanonicalUUID(job.AttemptID) {
		return false, op.ErrUnavailable
	}
	var rows []judgePriorityRow
	if err := getDB(ctx, r.primary).WithContext(ctx).Raw(judgePrioritySQL, job.AttemptID, job.SubmissionID).Scan(&rows).Error; err != nil {
		return false, contestDBError(ctx, err)
	}
	if len(rows) != 1 {
		return false, op.ErrUnavailable
	}
	contest, err := classifyJudgePriority(rows[0], job)
	if err != nil {
		return false, err
	}
	return contest, ctx.Err()
}

func classifyJudgePriority(row judgePriorityRow, job judge.JobMessage) (bool, error) {
	if row.StoredSubmissionID != job.SubmissionID || row.StoredProblemID != job.ProblemID || row.StoredUserID != job.UserID || row.StoredLanguage != job.Language || row.StoredSource != job.SourceCode || row.CurrentAttemptID != job.AttemptID || row.CurrentRevision == nil || *row.CurrentRevision <= 0 {
		return false, op.ErrUnavailable
	}
	if !row.HasOperation {
		if row.Operation.OperationID != "" || row.Operation.State != "" || len(row.Operation.Admission) != 0 || row.Operation.SubmissionID != 0 {
			return false, op.ErrUnavailable
		}
		if row.CurrentTrigger != string(entity.AttemptTriggerSubmission) && row.CurrentTrigger != string(entity.AttemptTriggerAdminRejudge) {
			return false, op.ErrUnavailable
		}
		return false, nil // Practice has no operation; Contest availability is irrelevant.
	}
	operation, err := contestOperationEntity(row.Operation)
	if err != nil || operation.State != op.Committed || operation.Admission == nil || operation.SubmissionID != job.SubmissionID || operation.UserID != job.UserID || operation.ProblemID != job.ProblemID || row.OriginalRevision == nil || *row.OriginalRevision <= 0 || *row.CurrentRevision < *row.OriginalRevision || row.OriginalTrigger == nil || *row.OriginalTrigger != string(entity.AttemptTriggerSubmission) {
		return false, op.ErrUnavailable
	}
	// Stored bytes and the job must also match the immutable admitted request,
	// including for administrative rejudges, which preserve source and language.
	if operation.Check(op.Request{
		OperationID: operation.OperationID, ContestID: operation.ContestID,
		UserID: operation.UserID, ProblemID: operation.ProblemID,
		Language: entity.Language(job.Language), SourceCode: job.SourceCode,
	}) != nil {
		return false, op.ErrUnavailable
	}
	if operation.AttemptID == job.AttemptID {
		if *row.CurrentRevision != *row.OriginalRevision || row.CurrentTrigger != string(entity.AttemptTriggerSubmission) {
			return false, op.ErrUnavailable
		}
		return true, nil
	}
	// Codex5-confirmed policy: administrative rejudges are Normal, including
	// Contest submissions. Require an actual newer ADMIN_REJUDGE association.
	if *row.CurrentRevision <= *row.OriginalRevision || row.CurrentTrigger != string(entity.AttemptTriggerAdminRejudge) {
		return false, op.ErrUnavailable
	}
	return false, nil
}
