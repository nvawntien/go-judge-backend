package user

import (
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	inbound "go-judge-system/services/submission/internal/application/port/inbound/user"
)

type LeaderboardHandler struct{ uc inbound.Leaderboard }

func NewLeaderboardHandler(uc inbound.Leaderboard) *LeaderboardHandler {
	return &LeaderboardHandler{uc}
}
func (h *LeaderboardHandler) Handle(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	response.HandleWithQueryAndClaims(c, h.uc.Execute, response.CodeSuccess)
}
