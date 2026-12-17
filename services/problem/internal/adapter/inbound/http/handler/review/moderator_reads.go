package review

import (
	"context"
	"io"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

// ModeratorReadService supplies the application's authorized wire projections.
type ModeratorReadService interface {
	Queue(context.Context, community.Actor, int, string) (community.ModeratorQueue, error)
	Detail(context.Context, community.Actor, string) (community.ModeratorDetail, error)
}

var _ ModeratorReadService = (*community.ModeratorReads)(nil)

type ModeratorReadHandler struct{ service ModeratorReadService }

func NewModeratorReadHandler(service ModeratorReadService) *ModeratorReadHandler {
	return &ModeratorReadHandler{service: service}
}

func (h *ModeratorReadHandler) Queue(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	actor, err := moderationActor(c)
	if err != nil {
		moderationFailure(c, err)
		return
	}
	if c.Request.Context().Err() != nil || h == nil || h.service == nil {
		moderationFailure(c, reviewlifecycle.ErrUnavailable)
		return
	}
	limit, cursor, err := moderatorReadQuery(c.Request.URL.RawQuery, false)
	if err == nil {
		err = moderatorReadBody(c)
	}
	if err != nil {
		moderationFailure(c, err)
		return
	}
	result, err := h.service.Queue(c.Request.Context(), actor, limit, cursor)
	if c.Request.Context().Err() != nil {
		err = reviewlifecycle.ErrUnavailable
	}
	if err != nil {
		moderationFailure(c, err)
		return
	}
	response.Success(c, response.CodeRetrieved, result)
}

func (h *ModeratorReadHandler) Detail(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	actor, err := moderationActor(c)
	if err != nil {
		moderationFailure(c, err)
		return
	}
	if c.Request.Context().Err() != nil || h == nil || h.service == nil {
		moderationFailure(c, reviewlifecycle.ErrUnavailable)
		return
	}
	reviewID := c.Param("review_id")
	if !moderationUUID(reviewID) {
		moderationFailure(c, reviewlifecycle.ErrInvalid)
		return
	}
	_, _, err = moderatorReadQuery(c.Request.URL.RawQuery, true)
	if err == nil {
		err = moderatorReadBody(c)
	}
	if err != nil {
		moderationFailure(c, err)
		return
	}
	result, err := h.service.Detail(c.Request.Context(), actor, reviewID)
	if c.Request.Context().Err() != nil {
		err = reviewlifecycle.ErrUnavailable
	}
	if err != nil {
		moderationFailure(c, err)
		return
	}
	response.Success(c, response.CodeRetrieved, result)
}

func moderatorReadQuery(raw string, detail bool) (int, string, error) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return 0, "", reviewlifecycle.ErrInvalid
	}
	limit, cursor := 20, ""
	for key, entries := range values {
		if detail || len(entries) != 1 {
			return 0, "", reviewlifecycle.ErrInvalid
		}
		switch key {
		case "limit":
			limit, err = strconv.Atoi(entries[0])
			if err != nil || limit < 1 || limit > 100 || strconv.Itoa(limit) != entries[0] {
				return 0, "", reviewlifecycle.ErrInvalid
			}
		case "cursor":
			cursor = entries[0]
			if len(cursor) == 0 || len(cursor) > 128 {
				return 0, "", reviewlifecycle.ErrInvalid
			}
		default:
			return 0, "", reviewlifecycle.ErrInvalid
		}
	}
	return limit, cursor, nil
}

// Probe one byte even when ContentLength is unknown (e.g. chunked requests).
// Authenticate before probing. Staff-only reads must also authorize staff first.
func moderatorReadBody(c *gin.Context) error {
	if c.Request.Context().Err() != nil {
		return reviewlifecycle.ErrUnavailable
	}
	if c.Request.Body == nil {
		if c.Request.ContentLength > 0 {
			return reviewlifecycle.ErrInvalid
		}
		return nil
	}
	var probe [1]byte
	n, err := io.ReadFull(c.Request.Body, probe[:])
	if c.Request.Context().Err() != nil {
		return reviewlifecycle.ErrUnavailable
	}
	if n != 0 {
		return reviewlifecycle.ErrInvalid
	}
	if err != io.EOF {
		return reviewlifecycle.ErrUnavailable
	}
	if c.Request.ContentLength > 0 {
		return reviewlifecycle.ErrInvalid
	}
	return nil
}
