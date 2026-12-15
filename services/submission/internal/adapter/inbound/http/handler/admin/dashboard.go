package admin

import (
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	inbound "go-judge-system/services/submission/internal/application/port/inbound/admin"
)

type DashboardHandler struct{ report inbound.Dashboard }

func NewDashboardHandler(uc inbound.Dashboard) *DashboardHandler { return &DashboardHandler{uc} }
func (h *DashboardHandler) Get(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	response.HandleWithQueryAndClaims(c, h.report.Report, response.CodeSuccess)
}
