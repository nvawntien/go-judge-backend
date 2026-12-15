package user

import (
	"context"
	"errors"
	"go-judge-system/pkg/contenttrack"
	"strings"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/submission/internal/application/dto"
	inbound "go-judge-system/services/submission/internal/application/port/inbound/user"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"go-judge-system/services/submission/internal/domain"
	"go-judge-system/services/submission/internal/domain/entity"
)

const (
	defaultSubmissionsPage  = 1
	defaultSubmissionsLimit = 20
	maxSubmissionsLimit     = 100
)

type listMySubmissionsUseCase struct {
	submissionRepo outbound.SubmissionRepository
}

func NewListMySubmissionsUseCase(
	submissionRepo outbound.SubmissionRepository,
) inbound.ListMySubmissionsUseCase {
	return &listMySubmissionsUseCase{submissionRepo: submissionRepo}
}

func (uc *listMySubmissionsUseCase) Execute(ctx context.Context, claims auth.Claims, req dto.ListMySubmissionsRequest) (dto.ListMySubmissionsResponse, error) {
	if strings.TrimSpace(claims.UserID) == "" || claims.Role == "" {
		return dto.ListMySubmissionsResponse{}, domain.ErrSubmissionUnauthenticated
	}
	if !claims.Role.AtLeast(rbac.RoleUser) {
		return dto.ListMySubmissionsResponse{}, domain.ErrSubmissionForbidden
	}

	page := defaultSubmissionsPage
	if req.Page != nil {
		if *req.Page <= 0 {
			return dto.ListMySubmissionsResponse{}, domain.ErrInvalidPage
		}
		page = *req.Page
	}

	limit := defaultSubmissionsLimit
	if req.Limit != nil {
		if *req.Limit <= 0 || *req.Limit > maxSubmissionsLimit {
			return dto.ListMySubmissionsResponse{}, domain.ErrInvalidLimit
		}
		limit = *req.Limit
	}

	status := strings.TrimSpace(req.Status)
	var statusFilter *string
	if status != "" {
		if _, ok := entity.ParseStatus(status); !ok {
			return dto.ListMySubmissionsResponse{}, domain.ErrInvalidSubmissionStatus
		}
		statusFilter = &status
	}

	language := strings.TrimSpace(req.Language)
	var languageFilter *string
	if language != "" {
		parsedLanguage, ok := entity.ParseLanguage(language)
		if !ok || !parsedLanguage.IsExecutable() {
			return dto.ListMySubmissionsResponse{}, domain.ErrInvalidLanguage
		}
		languageFilter = &language
	}

	if req.ProblemID != nil && *req.ProblemID <= 0 {
		return dto.ListMySubmissionsResponse{}, domain.ErrInvalidProblemID
	}

	actorUserID := claims.UserID
	result, err := uc.submissionRepo.List(ctx, outbound.ListSubmissionsFilter{
		UserID:         &actorUserID,
		IncludePremium: contenttrack.TrackAccess(contenttrack.BeyondLeetcode, claims.Role, claims.PremiumUntil, time.Now()) == contenttrack.Full,
		Status:         statusFilter,
		Language:       languageFilter,
		ProblemID:      req.ProblemID,
		Limit:          limit,
		Offset:         (page - 1) * limit,
	})
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return dto.ListMySubmissionsResponse{}, err
		}
		return dto.ListMySubmissionsResponse{}, domain.ErrInternalServer.Wrap(err)
	}

	ids := make([]int64, 0, len(result.Items))
	for _, submission := range result.Items {
		if submission == nil {
			return dto.ListMySubmissionsResponse{}, domain.ErrInternalServer
		}
		if !canReadSubmission(submission.PracticeTrack, claims, time.Now()) {
			return dto.ListMySubmissionsResponse{}, domain.ErrSubmissionNotFound
		}
		ids = append(ids, submission.ID)
	}

	summaries, err := uc.submissionRepo.ResultSummaries(ctx, ids)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return dto.ListMySubmissionsResponse{}, err
		}
		return dto.ListMySubmissionsResponse{}, domain.ErrInternalServer.Wrap(err)
	}

	items := make([]dto.SubmissionListItem, 0, len(result.Items))
	for _, submission := range result.Items {
		summary, found := summaries[submission.ID]
		passed, total := testcaseSummaryForStatus(submission.Status, summary, found)
		items = append(items, dto.SubmissionListItem{
			ID:              submission.ID,
			ProblemID:       submission.ProblemID,
			ProblemTitle:    submission.ProblemName,
			Language:        string(submission.Language),
			Status:          string(submission.Status),
			ExecutionTimeMS: submission.ExecutionTime,
			MemoryUsedKB:    submission.MemoryUsed,
			PassedTestCases: passed,
			TotalTestCases:  total,
			CreatedAt:       submission.CreatedAt,
		})
	}

	totalPages := 0
	if result.Total > 0 {
		totalPages = int((result.Total + int64(limit) - 1) / int64(limit))
	}

	return dto.ListMySubmissionsResponse{
		Items: items,
		Pagination: dto.PaginationResponse{
			Page:       page,
			Limit:      limit,
			Total:      result.Total,
			TotalPages: totalPages,
		},
	}, nil
}
