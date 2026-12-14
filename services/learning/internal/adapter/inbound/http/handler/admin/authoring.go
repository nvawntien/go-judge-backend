package admin

import (
	"context"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	"go-judge-system/services/learning/internal/adapter/inbound/http/handler/common"
	"go-judge-system/services/learning/internal/application/dto"
)

func (h *Handler) Create(c *gin.Context) { h.save(c, false) }
func (h *Handler) Update(c *gin.Context) { h.save(c, true) }
func (h *Handler) save(c *gin.Context, update bool) {
	a := common.Actor(c, true)
	var body dto.DefinitionDTO
	if !common.Decode(c, &body) {
		return
	}
	code := response.CodeCreated
	if update {
		if body.HasID() && (body.ID == "" || body.ID != c.Param("id")) {
			response.HandleError(c, response.NewAppError(response.CodeBadRequest, "body id must match path id", nil))
			return
		}
		body.ID = c.Param("id")
		code = response.CodeUpdated
	}
	response.HandleNoBody(c, func(ctx context.Context) (dto.DefinitionSavedResponse, error) {
		var err error
		if update {
			err = h.svc.Update(ctx, a, body.ToDefinition())
		} else {
			err = h.svc.Create(ctx, a, body.ToDefinition())
		}
		return dto.DefinitionSavedResponse{ID: body.ID}, common.MapError(ctx, err)
	}, code)
}
func (h *Handler) Definition(c *gin.Context) {
	a := common.Actor(c, true)
	response.HandleNoBody(c, func(ctx context.Context) (dto.DefinitionDTO, error) {
		r, err := h.svc.ReadDefinition(ctx, a, c.Param("id"))
		return dto.RoadmapDefinitionToHTTP(r), common.MapError(ctx, err)
	}, response.CodeRetrieved)
}
func (h *Handler) Templates(c *gin.Context) {
	a := common.Actor(c, true)
	response.HandleNoBody(c, func(ctx context.Context) (dto.TemplatesResponse, error) {
		definitions, err := h.svc.Templates(ctx, a)
		return dto.TemplatesToHTTP(definitions), common.MapError(ctx, err)
	}, response.CodeRetrieved)
}
