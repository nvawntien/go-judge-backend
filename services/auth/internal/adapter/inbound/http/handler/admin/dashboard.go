package admin

import (
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	"go-judge-system/services/auth/internal/application/port/inbound"
)

type DashboardHandler struct{ report inbound.Dashboard }

func NewDashboardHandler(uc inbound.Dashboard) *DashboardHandler { return &DashboardHandler{uc} }
func (h *DashboardHandler) Get(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	response.HandleWithQueryAndClaims(c, h.report.Report, response.CodeSuccess)
}
