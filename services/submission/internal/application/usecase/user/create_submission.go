package user

import (
	"context"
	"go-judge-system/pkg/contenttrack"
	"strings"
	"time"

	"go-judge-system/pkg/auth"
	pkgjudge "go-judge-system/pkg/judge"
	"go-judge-system/pkg/logger"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/submission/internal/application/dto"
	inbound "go-judge-system/services/submission/internal/application/port/inbound/user"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"go-judge-system/services/submission/internal/application/usecase/submissionwrite"
	"go-judge-system/services/submission/internal/domain"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
	"go.uber.org/zap"
)

type createSubmissionUseCase struct {
	submissionRepo outbound.SubmissionRepository
	attemptRepo    outbound.SubmissionAttemptRepository
	txManager      outbound.TransactionManager
	judgePublisher outbound.JudgePublisher
	attemptIDs     outbound.AttemptIDGenerator
	problemReader  outbound.ProblemReader
	cooldown       outbound.SubmissionCooldown
	log            *zap.Logger
}

func NewCreateSubmissionUseCase(
	submissionRepo outbound.SubmissionRepository,
	txManager outbound.TransactionManager,
	judgePublisher outbound.JudgePublisher,
	attemptIDs outbound.AttemptIDGenerator,
	problemReader outbound.ProblemReader,
	cooldown outbound.SubmissionCooldown,
	log *zap.Logger,
	attemptRepos ...outbound.SubmissionAttemptRepository,
) inbound.CreateSubmissionUseCase {
	var attemptRepo outbound.SubmissionAttemptRepository
	if len(attemptRepos) > 0 {
		attemptRepo = attemptRepos[0]
	}
	return &createSubmissionUseCase{
		submissionRepo: submissionRepo,
		attemptRepo:    attemptRepo,
		txManager:      txManager,
		judgePublisher: judgePublisher,
		attemptIDs:     attemptIDs,
		problemReader:  problemReader,
		cooldown:       cooldown,
		log:            log,
	}
}

func (uc *createSubmissionUseCase) Execute(
	ctx context.Context,
	claims auth.Claims,
	req dto.CreateSubmissionRequest,
) (dto.CreateSubmissionResponse, error) {
	if strings.TrimSpace(claims.UserID) == "" || claims.Role == "" {
		return dto.CreateSubmissionResponse{}, response.NewAppError(response.CodeUnauthorized, "unauthorized", nil)
	}
	if !claims.Role.AtLeast(rbac.RoleUser) {
		return dto.CreateSubmissionResponse{}, domain.ErrProblemActorForbidden
	}

	if err := req.ValidateContestFields(); err != nil {
		return dto.CreateSubmissionResponse{}, contestSubmissionError(err)
	}
	if req.ContestID != nil {
		return dto.CreateSubmissionResponse{}, contestSubmissionError(op.ErrUnavailable)
	}

	if req.ProblemID <= 0 {
		return dto.CreateSubmissionResponse{}, domain.ErrInvalidProblemID
	}

	language, ok := entity.ParseLanguage(req.Language)
	if !ok || !language.IsExecutable() {
		return dto.CreateSubmissionResponse{}, domain.ErrInvalidLanguage
	}

	if strings.TrimSpace(req.SourceCode) == "" {
		return dto.CreateSubmissionResponse{}, domain.ErrInvalidSourceCode
	}
	if len(req.SourceCode) > entity.MaxSourceCodeBytes {
		return dto.CreateSubmissionResponse{}, domain.ErrSourceCodeTooLarge
	}

	problem, err := uc.problemReader.GetProblem(ctx, req.ProblemID, dto.ProblemActor{
		UserID:       claims.UserID,
		Role:         claims.Role,
		PremiumUntil: claims.PremiumUntil,
	})
	if err != nil {
		return dto.CreateSubmissionResponse{}, err
	}
	if !problem.Track.Valid() {
		return dto.CreateSubmissionResponse{}, domain.ErrProblemServiceUnavailable
	}
	if !allowsPractice(problem, claims, time.Now()) {
		return dto.CreateSubmissionResponse{}, domain.ErrProblemNotFound
	}

	if err := pkgjudge.ValidateComponent(problem.JudgeMode, problem.ForbidIncludes, string(language), req.SourceCode); err != nil {
		return dto.CreateSubmissionResponse{}, domain.ErrInvalidSourceCode
	}
	if uc.cooldown == nil {
		return dto.CreateSubmissionResponse{}, domain.ErrSubmissionCooldownUnavailable
	}

	cooldownResult, err := uc.cooldown.Acquire(ctx, claims.UserID, problem.ID)
	if err != nil {
		return dto.CreateSubmissionResponse{}, domain.ErrSubmissionCooldownUnavailable.Wrap(err)
	}
	if !cooldownResult.Allowed {
		return dto.CreateSubmissionResponse{}, response.NewRateLimitError(
			"You're submitting too quickly. Please try again shortly.",
			cooldownResult.RetryAfter,
		)
	}

	attemptID := strings.TrimSpace(uc.attemptIDs.NewAttemptID())
	if attemptID == "" {
		return dto.CreateSubmissionResponse{}, domain.ErrInternalServer.Wrap(domain.ErrInvalidJudgeResult)
	}

	submission := entity.NewSubmission(
		problem.ID,
		problem.Title,
		claims.UserID,
		claims.Username,
		language,
		req.SourceCode,
		attemptID,
	)

	submission.PracticeTrack = &problem.Track

	err = uc.txManager.ExecuteInTx(ctx, func(txCtx context.Context) error {
		return submissionwrite.Persist(txCtx, uc.submissionRepo, uc.attemptRepo, uc.judgePublisher, submission, problem.Slug)
	})
	if err != nil {
		return dto.CreateSubmissionResponse{}, domain.ErrInternalServer.Wrap(err)
	}

	logCtx := pkgjudge.AttemptContext(ctx, pkgjudge.CorrelationID(ctx, attemptID), attemptID)
	if uc.log != nil {
		logger.FromContext(logCtx, uc.log).Info("Submission created", zap.String("event", "submission.created"), zap.Int64("submission_id", submission.ID), zap.Int64("problem_id", submission.ProblemID), zap.String("attempt_id", attemptID))
	}
	return dto.CreateSubmissionResponse{
		ID:           submission.ID,
		ProblemID:    submission.ProblemID,
		ProblemTitle: submission.ProblemName,
		Language:     string(submission.Language),
		Status:       string(submission.Status),
		CreatedAt:    submission.CreatedAt,
	}, nil
}

func allowsPractice(problem dto.ProblemMetadata, claims auth.Claims, now time.Time) bool {
	if problem.Track == contenttrack.BeyondLeetcode && !problem.PremiumAccessChecked {
		return false
	}
	return contenttrack.TrackAccess(problem.Track, claims.Role, claims.PremiumUntil, now) == contenttrack.Full
}
