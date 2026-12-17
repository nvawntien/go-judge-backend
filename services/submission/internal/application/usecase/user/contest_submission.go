package user

import (
	"context"
	"errors"
	"reflect"
	"strings"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/submission/internal/application/dto"
	inbound "go-judge-system/services/submission/internal/application/port/inbound/user"
	"go-judge-system/services/submission/internal/domain"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"go-judge-system/services/submission/internal/domain/entity"
)

// ContestSubmissionRunner is implemented by the existing contest.Operations.
// It owns admission, retry identity and the atomic submission/attempt/outbox write.
type ContestSubmissionRunner interface {
	Execute(context.Context, auth.Claims, op.Request) (*entity.Submission, error)
}

type createSubmissionWithContestUseCase struct {
	practice inbound.CreateSubmissionUseCase
	contest  ContestSubmissionRunner
}

func NewCreateSubmissionWithContestUseCase(practice inbound.CreateSubmissionUseCase, contest ContestSubmissionRunner) inbound.CreateSubmissionUseCase {
	// A typed nil runner is also an unconfigured dependency.
	if contest != nil {
		v := reflect.ValueOf(contest)
		switch v.Kind() {
		case reflect.Ptr, reflect.Interface, reflect.Func, reflect.Map, reflect.Slice, reflect.Chan:
			if v.IsNil() {
				contest = nil
			}
		}
	}
	return &createSubmissionWithContestUseCase{practice: practice, contest: contest}
}

func (u *createSubmissionWithContestUseCase) Execute(ctx context.Context, claims auth.Claims, req dto.CreateSubmissionRequest) (dto.CreateSubmissionResponse, error) {
	if err := req.ValidateContestFields(); err != nil {
		return dto.CreateSubmissionResponse{}, contestSubmissionError(err)
	}
	if req.ContestID == nil {
		return u.practice.Execute(ctx, claims, req)
	}
	if strings.TrimSpace(claims.UserID) == "" || claims.Role == "" {
		return dto.CreateSubmissionResponse{}, domain.ErrSubmissionUnauthenticated
	}
	if !op.CanonicalUUID(claims.UserID) || !claims.Role.AtLeast(rbac.RoleUser) {
		return dto.CreateSubmissionResponse{}, contestSubmissionError(op.ErrUnauthorized)
	}
	language, ok := entity.ParseLanguage(req.Language)
	if !ok || !language.IsExecutable() {
		return dto.CreateSubmissionResponse{}, domain.ErrInvalidLanguage
	}
	request := op.Request{ContestID: *req.ContestID, OperationID: *req.OperationID, UserID: claims.UserID, ProblemID: req.ProblemID, Language: language, SourceCode: req.SourceCode}
	if err := request.Validate(); err != nil {
		return dto.CreateSubmissionResponse{}, contestSubmissionError(err)
	}
	if err := ctx.Err(); err != nil {
		return dto.CreateSubmissionResponse{}, contestSubmissionError(err)
	}
	if u.contest == nil {
		return dto.CreateSubmissionResponse{}, contestSubmissionError(op.ErrUnavailable)
	}
	submission, err := u.contest.Execute(ctx, claims, request)
	if err != nil {
		return dto.CreateSubmissionResponse{}, contestSubmissionError(err)
	}
	if err := ctx.Err(); err != nil {
		return dto.CreateSubmissionResponse{}, contestSubmissionError(err)
	}
	if submission == nil || submission.ID <= 0 || submission.UserID != claims.UserID || submission.ProblemID != request.ProblemID || submission.Language != language {
		return dto.CreateSubmissionResponse{}, contestSubmissionError(op.ErrUnavailable)
	}
	return dto.CreateSubmissionResponse{
		ID: submission.ID, ProblemID: submission.ProblemID, ProblemTitle: submission.ProblemName,
		Language: string(submission.Language), Status: string(submission.Status), CreatedAt: submission.CreatedAt,
	}, nil
}

func contestSubmissionError(err error) error {
	code, message := response.CodeServiceUnavailable, "contest submission unavailable; retry the identical operation and payload"
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
	case errors.Is(err, op.ErrInvalid):
		code, message = response.CodeBadRequest, "invalid contest submission"
	case errors.Is(err, op.ErrUnauthorized):
		code, message = response.CodeForbidden, "contest submission forbidden"
	case errors.Is(err, op.ErrConflict), errors.Is(err, op.ErrAborted):
		code, message = response.CodeConflict, "contest submission operation conflict"
	}
	return response.NewAppError(code, message, err)
}
