package http

import (
	"errors"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/response"
	"go-judge-system/services/analytics/internal/application/port/inbound"
	"go-judge-system/services/analytics/internal/domain"
)

type Handler struct{ Service inbound.Analytics }

func (h Handler) Activity(c *gin.Context) {
	claims, ok := auth.GetClaims(c)
	if !ok {
		response.Error(c, response.CodeUnauthorized, "authentication required")
		return
	}
	values := c.Request.URL.Query()
	if len(values) != 1 || len(values["month"]) != 1 {
		response.Error(c, response.CodeBadRequest, "one month required")
		return
	}
	data, err := h.Service.Report(c.Request.Context(), claims.Role, values.Get("month"))
	switch {
	case errors.Is(err, domain.ErrMonth):
		response.Error(c, response.CodeBadRequest, "invalid month")
	case errors.Is(err, domain.ErrAccess):
		response.Error(c, response.CodeForbidden, "administrator required")
	case err != nil:
		response.Error(c, response.CodeInternalServer, "report unavailable")
	default:
		response.Success(c, response.CodeSuccess, data)
	}
}
