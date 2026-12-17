package contestreservation

import (
	"context"
	"errors"
	"strings"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/problem/internal/application/dto"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/application/usecase"
	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
)

type StatementParams struct {
	ContestID string `uri:"contest_id" binding:"required"`
	ProblemID int64  `uri:"problem_id" binding:"required,gt=0"`
}

type StatementUseCase struct {
	repository outbound.ContestStatementRepository
	authority  outbound.ContestStatementAuthority
	accounts   outbound.CurrentStatementAccount
}

func NewStatement(repository outbound.ContestStatementRepository, authority outbound.ContestStatementAuthority, accounts outbound.CurrentStatementAccount) *StatementUseCase {
	return &StatementUseCase{repository: repository, authority: authority, accounts: accounts}
}

func statementError(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	for _, known := range []error{domain.ErrPermissionDenied, domain.ErrProblemNotFound, domain.ErrInvalidInput, reservation.ErrConflict} {
		if errors.Is(err, known) {
			return known
		}
	}
	return reservation.ErrStatementUnavailable
}

func (u *StatementUseCase) Execute(ctx context.Context, claims auth.Claims, params StatementParams) (dto.ProblemDetailResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return dto.ProblemDetailResponse{}, err
	}
	if !reservation.ValidUUID(claims.UserID) || strings.TrimSpace(claims.Username) == "" || !claims.Role.AtLeast(rbac.RoleUser) {
		return dto.ProblemDetailResponse{}, response.NewAppError(response.CodeUnauthorized, "unauthorized", nil)
	}
	request := reservation.StatementRequest{UserID: claims.UserID, ContestID: params.ContestID, ProblemID: params.ProblemID}
	if err := request.Validate(); err != nil {
		return dto.ProblemDetailResponse{}, err
	}
	if u == nil || u.repository == nil || u.authority == nil || u.accounts == nil {
		return dto.ProblemDetailResponse{}, reservation.ErrStatementUnavailable
	}
	actorID, err := u.accounts.ResolveCurrentAccount(ctx, claims.Username)
	if err != nil {
		return dto.ProblemDetailResponse{}, statementError(ctx, err)
	}
	if ctx.Err() != nil {
		return dto.ProblemDetailResponse{}, ctx.Err()
	}
	if actorID != request.UserID || !reservation.ValidUUID(actorID) {
		return dto.ProblemDetailResponse{}, domain.ErrPermissionDenied
	}
	access, err := u.authority.AuthorizeStatement(ctx, request)
	if err != nil {
		return dto.ProblemDetailResponse{}, statementError(ctx, err)
	}
	if ctx.Err() != nil {
		return dto.ProblemDetailResponse{}, ctx.Err()
	}
	if err := access.Validate(request); err != nil {
		return dto.ProblemDetailResponse{}, err
	}
	problem, err := u.repository.GetContestStatement(ctx, access)
	if err != nil {
		return dto.ProblemDetailResponse{}, statementError(ctx, err)
	}
	if ctx.Err() != nil {
		return dto.ProblemDetailResponse{}, ctx.Err()
	}
	if problem == nil || problem.ID != request.ProblemID || problem.Track != contenttrack.DSA || problem.IsDeleted() {
		return dto.ProblemDetailResponse{}, domain.ErrProblemNotFound
	}
	return dto.ProblemDetailResponse{ProblemResponse: usecase.MapProblemToResponse(problem, false)}, nil
}
