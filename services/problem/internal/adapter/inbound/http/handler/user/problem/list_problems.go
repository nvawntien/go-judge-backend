package problem

import (
	"context"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/response"
	"go-judge-system/services/problem/internal/adapter/inbound/http/catalogquery"
	"go-judge-system/services/problem/internal/application/dto"
	inbound "go-judge-system/services/problem/internal/application/port/inbound/user"

	"github.com/gin-gonic/gin"
)

type ListProblemsHandler struct {
	uc inbound.ListProblemsUseCase
}

func NewListProblemsHandler(uc inbound.ListProblemsUseCase) *ListProblemsHandler {
	return &ListProblemsHandler{uc: uc}
}

func (h *ListProblemsHandler) Handle(c *gin.Context) {
	if !catalogquery.Validate(c) {
		return
	}

	response.HandleWithQuery(c, h.uc.Execute, response.CodeSuccess)
}

func (h *ListProblemsHandler) HandlePersonal(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !catalogquery.Validate(c) {
		return
	}
	response.HandleWithQueryAndClaims(c, func(ctx context.Context, actor auth.Claims, req dto.ListProblemsRequest) (dto.ListProblemsResponse, error) {
		req.Actor = actor
		return h.uc.Execute(ctx, req)
	}, response.CodeSuccess)
}
