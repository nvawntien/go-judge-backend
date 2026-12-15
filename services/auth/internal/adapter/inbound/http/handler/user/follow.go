package user

import (
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	"go-judge-system/services/auth/internal/application/port/inbound"
)

type FollowHandler struct{ uc inbound.Follow }

func NewFollowHandler(uc inbound.Follow) *FollowHandler { return &FollowHandler{uc} }
func (h *FollowHandler) State(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	response.HandleWithParamsAndClaims(c, h.uc.State, response.CodeSuccess)
}
func (h *FollowHandler) Add(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	response.HandleWithParamsAndClaims(c, h.uc.Add, response.CodeSuccess)
}
func (h *FollowHandler) Remove(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	response.HandleWithParamsAndClaims(c, h.uc.Remove, response.CodeSuccess)
}
func (h *FollowHandler) List(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	response.HandleWithParamsAndQuery(c, h.uc.List, response.CodeSuccess)
}
