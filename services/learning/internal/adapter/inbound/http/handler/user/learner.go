package user

import (
	"context"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/response"
	"go-judge-system/services/learning/internal/adapter/inbound/http/handler/common"
	"go-judge-system/services/learning/internal/application/dto"
	"strconv"
)

func (h *Handler) PublicCatalog(c *gin.Context)   { h.catalog(c, false) }
func (h *Handler) PersonalCatalog(c *gin.Context) { h.catalog(c, true) }
func (h *Handler) catalog(c *gin.Context, private bool) {
	a := common.Actor(c, private)
	limit := 20
	if raw, exists := c.GetQuery("limit"); exists {
		var err error
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 50 {
			response.HandleError(c, response.NewAppError(response.CodeBadRequest, "limit must be between 1 and 50", nil))
			return
		}
	}
	response.HandleNoBody(c, func(ctx context.Context) (dto.CatalogResponse, error) {
		page, err := h.svc.Catalog(ctx, a, contenttrack.Track(c.Query("track")), c.Query("after"), limit, h.now)
		return dto.CatalogToHTTP(page), common.MapError(ctx, err)
	}, response.CodeRetrieved)
}
func (h *Handler) PublicRoadmap(c *gin.Context)   { h.read(c, false) }
func (h *Handler) PersonalRoadmap(c *gin.Context) { h.read(c, true) }
func (h *Handler) read(c *gin.Context, private bool) {
	a := common.Actor(c, private)
	response.HandleNoBody(c, func(ctx context.Context) (dto.RoadmapResponse, error) {
		v, err := h.svc.Read(ctx, a, c.Param("id"), h.now)
		return dto.RoadmapToHTTP(v), common.MapError(ctx, err)
	}, response.CodeRetrieved)
}
func (h *Handler) PublicNode(c *gin.Context)   { h.readNode(c, false) }
func (h *Handler) PersonalNode(c *gin.Context) { h.readNode(c, true) }
func (h *Handler) readNode(c *gin.Context, private bool) {
	a := common.Actor(c, private)
	response.HandleNoBody(c, func(ctx context.Context) (dto.NodeResponse, error) {
		v, err := h.svc.ReadNode(ctx, a, c.Param("id"), c.Param("node"), h.now)
		return dto.NodeToHTTP(v), common.MapError(ctx, err)
	}, response.CodeRetrieved)
}
func (h *Handler) ContinueLearning(c *gin.Context) {
	a := common.Actor(c, true)
	response.HandleNoBody(c, func(ctx context.Context) (dto.ContinueResponse, error) {
		views, err := h.svc.Continue(ctx, a, h.now)
		return dto.ContinueToHTTP(views), common.MapError(ctx, err)
	}, response.CodeRetrieved)
}
func (h *Handler) Follow(c *gin.Context) {
	a := common.Actor(c, true)
	var body dto.FollowRequest
	if !common.Decode(c, &body) {
		return
	}
	if body.Followed == nil {
		response.HandleError(c, response.NewAppError(response.CodeBadRequest, "followed is required", nil))
		return
	}
	response.HandleNoBody(c, func(ctx context.Context) (dto.FollowResponse, error) {
		err := h.svc.Follow(ctx, a, c.Param("id"), *body.Followed, h.now)
		return dto.FollowResponse{Followed: *body.Followed}, common.MapError(ctx, err)
	}, response.CodeUpdated)
}
func (h *Handler) MarkReading(c *gin.Context) {
	a := common.Actor(c, true)
	var body struct{}
	if !common.Decode(c, &body) {
		return
	}
	response.HandleNoBody(c, func(ctx context.Context) (dto.ReadingResponse, error) {
		err := h.svc.MarkReading(ctx, a, c.Param("id"), c.Param("node"), h.now)
		return dto.ReadingResponse{ReadingDone: true}, common.MapError(ctx, err)
	}, response.CodeUpdated)
}
