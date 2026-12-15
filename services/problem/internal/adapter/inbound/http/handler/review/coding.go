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
type CodingHandler struct {
	Service CodingService
	Reader  community.InterviewReader
}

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

func (h *CodingHandler) List(c *gin.Context) {
	actor, err := moderationActor(c)
	if err != nil {
		moderationFailure(c, err)
		return
	}
	query := c.Request.URL.Query()
	if len(query) > 0 && (len(query) != 1 || len(query["after"]) != 1 || query.Get("after") == "") {
		moderationFailure(c, d.ErrInvalid)
		return
	}
	rows, next, err := community.Interviews(c.Request.Context(), h.Reader, actor, query.Get("after"))
	if err != nil {
		moderationFailure(c, err)
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, v := range rows {
		items = append(items, gin.H{"review_id": v.ReviewID, "revision_id": v.RevisionID, "title": v.Title, "statement": v.Statement, "input_format": v.Input, "output_format": v.Output, "difficulty": v.Difficulty, "track": v.Track, "companies": v.Companies, "time_limit": v.TimeLimit, "memory_limit": v.MemoryLimit, "can_claim": v.CanClaim, "can_decide": v.CanDecide})
	}
	response.Success(c, response.CodeRetrieved, gin.H{"items": items, "next": next})
}
