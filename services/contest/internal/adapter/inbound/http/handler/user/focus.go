package user

import (
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/response"
	"go-judge-system/services/contest/internal/adapter/inbound/http/handler"
	"go-judge-system/services/contest/internal/application"
)

type Focus struct{ UseCase *application.Focus }

func (h Focus) Report(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	var req struct {
		Event string `json:"event_id"`
	}
	if handler.DecodeRequest(c, &req) != nil {
		handler.WriteError(c, application.ErrInvalid)
		return
	}
	actor, _ := auth.GetClaims(c)
	n, err := h.UseCase.Report(c.Request.Context(), c.Param("contest_id"), req.Event, actor)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	response.Success(c, response.CodeSuccess, gin.H{"count": n, "flagged": n >= application.SwitchThreshold})
}
func (h Focus) Review(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	actor, _ := auth.GetClaims(c)
	ids, err := h.UseCase.Review(c.Request.Context(), c.Param("contest_id"), actor)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	response.Success(c, response.CodeRetrieved, gin.H{"user_ids": ids})
}
