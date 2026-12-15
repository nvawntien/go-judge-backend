package outbound

import (
	"context"
	"time"

	pkgjudge "go-judge-system/pkg/judge"
	"go-judge-system/services/submission/internal/domain/entity"
)

type SubmissionRepository interface {
	Create(ctx context.Context, submission *entity.Submission) error
	GetByID(ctx context.Context, id int64) (*entity.Submission, error)
	GetByIDForUpdate(ctx context.Context, id int64) (*entity.Submission, error)
	Update(ctx context.Context, submission *entity.Submission) error
	List(ctx context.Context, filter ListSubmissionsFilter) (ListSubmissionsResult, error)
	ResultSummaries(ctx context.Context, submissionIDs []int64) (map[int64]SubmissionResultSummary, error)
}

// CurrentSubmissionDetailRepository reads submission metadata and its current
// attempt summary from the same snapshot. A nil ownerID allows a privileged
// read. Missing and filtered submissions both return ErrSubmissionNotFound.
type CurrentSubmissionDetailRepository interface {
	GetCurrentDetail(ctx context.Context, id int64, ownerID *string) (*entity.Submission, SubmissionResultSummary, error)
}

// ProfileStatsRepository reads bounded, submission-owned aggregates for one
// authenticated user's profile. It deliberately aggregates the mutable current
// submission state rather than historical attempt/result rows.
type ProfileStatsRepository interface {
	GetUserProfileStats(ctx context.Context, userID string, activitySince time.Time) (UserProfileStats, error)
}

// PublicUserResolver confirms that an Auth-owned account is currently allowed
// to have public Submission-owned statistics served for it.
type PublicUserResolver interface {
	ResolvePublicUser(ctx context.Context, username string) (PublicUser, error)
}

type PublicUser struct {
	ID       string
	Username string
}

type UserProfileStats struct {
	TotalSubmissions    int64
	AttemptedProblems   int64
	AcceptedSubmissions int64
	SolvedProblems      int64
	Verdicts            []ProfileStatsVerdict
	Languages           []ProfileStatsLanguage
	Activity            []ProfileStatsActivity
}

type ProfileStatsVerdict struct {
	Verdict string
	Count   int64
}

type ProfileStatsLanguage struct {
	Language string
	Count    int64
}

type ProfileStatsActivity struct {
	Date  string
	Count int64
}

type SubmissionAttemptRepository interface {
	Create(ctx context.Context, attempt *entity.SubmissionAttempt) error
	GetByAttemptID(ctx context.Context, attemptID string) (*entity.SubmissionAttempt, error)
	MarkCompleted(ctx context.Context, attemptID string, status entity.Status, testcaseVersion *int, testCount *int, datasetChecksum *string) error
}

type SubmissionStreamSnapshotRepository interface {
	GetStreamSnapshot(ctx context.Context, submissionID int64) (*entity.SubmissionStreamSnapshot, error)
}

type ListSubmissionsFilter struct {
	IncludePremium bool
	UserID         *string
	Status         *string
	Language       *string
	ProblemID      *int64
	Limit          int
	Offset         int
}

type ListSubmissionsResult struct {
	Items []*entity.Submission
	Total int64
}

type SubmissionResultSummary struct {
	SubmissionID int64
	Passed       int
	Total        int
}

type SubmissionResultRepository interface {
	GetBySubmissionID(ctx context.Context, submissionID int64) ([]*entity.SubmissionResult, error)
	GetBySubmissionIDAndAttemptID(ctx context.Context, submissionID int64, attemptID string) ([]*entity.SubmissionResult, error)
	DeleteBySubmissionID(ctx context.Context, submissionID int64) error
	ReplaceBySubmissionIDAndAttemptID(ctx context.Context, submissionID int64, attemptID string, results []*entity.SubmissionResult) error
}

type TransactionManager interface {
	ExecuteInTx(ctx context.Context, fn func(txCtx context.Context) error) error
}

type OutboxRepository interface {
	Create(ctx context.Context, message *entity.OutboxMessage) error
	GetPending(ctx context.Context, limit int) ([]*entity.OutboxMessage, error)
	MarkPublished(ctx context.Context, id int64) error
	MarkFailed(ctx context.Context, id int64, errReason string) error
}

type JudgePublisher interface {
	Publish(ctx context.Context, job pkgjudge.JobMessage) error
}

type AttemptIDGenerator interface {
	NewAttemptID() string
}

// SubmissionCooldown atomically admits one official submission for a user and
// problem pair. A denied acquisition must not create judge workload.
type SubmissionCooldown interface {
	Acquire(ctx context.Context, userID string, problemID int64) (SubmissionCooldownResult, error)
}

type SubmissionCooldownResult struct {
	Allowed    bool
	RetryAfter time.Duration
}

type SubmissionStreamTicketService interface {
	Issue(userID string, submissionID int64, accessUntil int64) (ticket string, expiresAt time.Time, err error)
	Verify(ticket string) (entity.SubmissionStreamTicketClaims, error)
}

type SubmissionEventHub interface {
	Subscribe(submissionID int64) (events <-chan entity.SubmissionEvent, unsubscribe func())
	Publish(event entity.SubmissionEvent)
}

// OutboxObserver is an owning-database, read-only telemetry port.
type OutboxObserver interface {
	Observe(context.Context) (OutboxObservation, error)
}
type OutboxObservation struct {
	Pending, Exhausted int64
	Oldest             *time.Time
}
