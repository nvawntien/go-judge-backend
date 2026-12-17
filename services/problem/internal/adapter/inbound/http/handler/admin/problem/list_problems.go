package problem

import (
	"go-judge-system/pkg/response"
	"go-judge-system/services/problem/internal/adapter/inbound/http/catalogquery"
	inbound "go-judge-system/services/problem/internal/application/port/inbound/admin"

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

	response.HandleWithQueryAndClaims(c, h.uc.Execute, response.CodeSuccess)
}
