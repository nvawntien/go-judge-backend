package problem

import (
	"context"
	"strings"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/problem/internal/application/dto"
	inbound "go-judge-system/services/problem/internal/application/port/inbound/user"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/entity"
)

type listProblemsUseCase struct {
	problemRepo outbound.ProblemRepository
}

func NewListProblemsUseCase(problemRepo outbound.ProblemRepository) inbound.ListProblemsUseCase {
	return &listProblemsUseCase{problemRepo: problemRepo}
}

func (uc *listProblemsUseCase) Execute(ctx context.Context, req dto.ListProblemsRequest) (dto.ListProblemsResponse, error) {
	tracks, trackErr := usecase.CatalogTrackSelection(req.Track, false)
	if trackErr != nil {
		return dto.ListProblemsResponse{}, trackErr
	}
	page := req.Page
	if page <= 0 {
		page = 1
	}

	limit := req.Limit
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	difficulty := strings.ToLower(strings.TrimSpace(req.Difficulty))
	if difficulty != "" && !isValidDifficulty(difficulty) {
		return dto.ListProblemsResponse{}, domain.ErrInvalidDifficulty
	}

	search := strings.TrimSpace(req.Search)
	tagSlug := strings.ToLower(strings.TrimSpace(req.TagSlug))
	offset := (page - 1) * limit
	premium := tracks.Track == contenttrack.BeyondLeetcode
	entitled := func() bool {
		return strings.TrimSpace(req.Actor.UserID) != "" && contenttrack.TrackAccess(tracks.Track, req.Actor.Role, req.Actor.PremiumUntil, time.Now()) == contenttrack.Full
	}
	includeTags := premium && entitled()
	if premium {
		if tagSlug != "" && !includeTags {
			return dto.ListProblemsResponse{Items: []dto.ProblemResponse{}, Page: page, Limit: limit}, nil
		}
		tracks.AllowPremium = true
	}

	problems, err := uc.problemRepo.List(ctx, offset, limit, difficulty, search, tagSlug, false, tracks)
	if err != nil {
		return dto.ListProblemsResponse{}, domain.ErrInternalServer.Wrap(err)
	}

	total, err := uc.problemRepo.Count(ctx, difficulty, search, tagSlug, false, tracks)
	if err != nil {
		return dto.ListProblemsResponse{}, domain.ErrInternalServer.Wrap(err)
	}

	items := make([]dto.ProblemResponse, 0, len(problems))
	for _, problem := range problems {
		if problem == nil || problem.IsHidden || problem.IsDeleted() || !problem.Track.Valid() || (problem.Track == contenttrack.BeyondLeetcode) != premium {
			return dto.ListProblemsResponse{}, domain.ErrInvalidInput
		}
		if premium {
			item := dto.ProblemResponse{
				ID: problem.ID, Track: problem.Track, Slug: problem.TitleSlug,
				Title: problem.Title, Difficulty: string(problem.Difficulty),
			}
			if includeTags {
				for _, tag := range problem.Tags {
					if tag.IsActive {
						item.Tags = append(item.Tags, usecase.MapTagToResponse(&tag))
					}
				}
			}
			items = append(items, item)
			continue
		}
		items = append(items, usecase.MapProblemToResponse(problem, false))
	}

	if includeTags && !entitled() {
		return dto.ListProblemsResponse{}, domain.ErrPermissionDenied
	}
	return dto.ListProblemsResponse{
		Items: items,
		Total: total,
		Page:  page,
		Limit: limit,
	}, nil
}

func isValidDifficulty(difficulty string) bool {
	switch difficulty {
	case string(entity.Easy), string(entity.Medium), string(entity.Hard):
		return true
	default:
		return false
	}
}
