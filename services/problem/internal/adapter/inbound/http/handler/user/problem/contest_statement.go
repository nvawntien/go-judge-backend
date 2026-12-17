package problem

import (
	"context"
	"strconv"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/response"
	"go-judge-system/services/problem/internal/application/dto"
	statement "go-judge-system/services/problem/internal/application/usecase/contestreservation"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
)

type ContestStatementUseCase interface {
	Execute(context.Context, auth.Claims, statement.StatementParams) (dto.ProblemDetailResponse, error)
}

type ContestStatementHandler struct{ usecase ContestStatementUseCase }

func NewContestStatementHandler(usecase ContestStatementUseCase) *ContestStatementHandler {
	return &ContestStatementHandler{usecase: usecase}
}

func (h *ContestStatementHandler) Handle(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	claims, ok := auth.GetClaims(c)
	if !ok {
		response.HandleError(c, response.NewAppError(response.CodeUnauthorized, "unauthorized", nil))
		return
	}
	id, err := strconv.ParseInt(c.Param("problem_id"), 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != c.Param("problem_id") || !reservation.ValidUUID(c.Param("contest_id")) {
		response.HandleError(c, response.NewAppError(response.CodeBadRequest, "invalid Contest statement identity", nil))
		return
	}
	if h == nil || h.usecase == nil {
		response.HandleError(c, reservation.ErrStatementUnavailable)
		return
	}
	result, err := h.usecase.Execute(c.Request.Context(), claims, statement.StatementParams{ContestID: c.Param("contest_id"), ProblemID: id})
	if err != nil {
		response.HandleError(c, err)
		return
	}
	if err := c.Request.Context().Err(); err != nil {
		response.HandleError(c, err)
		return
	}
	response.Success(c, response.CodeSuccess, result)
}
