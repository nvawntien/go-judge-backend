package problem

import (
	"context"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/response"
	"go-judge-system/services/problem/internal/application/dto"
	inbound "go-judge-system/services/problem/internal/application/port/inbound/user"

	"github.com/gin-gonic/gin"
)

type GetProblemHandler struct {
	uc inbound.GetProblemUseCase
}

func NewGetProblemHandler(uc inbound.GetProblemUseCase) *GetProblemHandler {
	return &GetProblemHandler{uc: uc}
}

func (h *GetProblemHandler) Handle(c *gin.Context) {
	response.HandleWithParams(c, h.uc.Execute, response.CodeSuccess)
}

func (h *GetProblemHandler) HandlePersonal(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	response.HandleWithParamsAndClaims(c, func(ctx context.Context, actor auth.Claims, req dto.ProblemSlugRequest) (dto.ProblemDetailResponse, error) {
		req.Actor = actor
		return h.uc.Execute(ctx, req)
	}, response.CodeSuccess)
}
