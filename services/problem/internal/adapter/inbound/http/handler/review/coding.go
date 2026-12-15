package review

import (
	"context"
	"strconv"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	"go-judge-system/services/problem/internal/application/usecase/community"
	d "go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type CodingService interface {
	Submit(context.Context, community.Actor, community.CodingRequest) (d.Outcome, error)
}
type CodingHandler struct{ Service CodingService }

func (h *CodingHandler) Submit(c *gin.Context) {
	actor, err := quizAuthor(c)
	if err != nil {
		moderationFailure(c, err)
		return
	}
	slug := c.Param("problem_id")
	id, err := strconv.ParseInt(slug, 10, 64)
	var body struct {
		CommandID string `json:"command_id"`
		Language  string `json:"language"`
		Source    string `json:"source"`
	}
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != slug || c.Request.URL.RawQuery != "" || strictAuthoringBody(c.Request.Body, 512*1024, &body, "command_id", "language", "source") != nil {
		moderationFailure(c, d.ErrInvalid)
		return
	}
	out, err := h.Service.Submit(c.Request.Context(), actor, community.CodingRequest{ProblemID: id, CommandID: body.CommandID, Language: body.Language, Source: body.Source})
	if err != nil {
		moderationFailure(c, err)
		return
	}
	response.Success(c, response.CodeSuccess, struct {
		ReviewID string `json:"review_id"`
	}{out.ID})
}
