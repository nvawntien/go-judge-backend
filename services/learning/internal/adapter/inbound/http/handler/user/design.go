package user

import (
	"context"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	"go-judge-system/services/learning/internal/adapter/inbound/http/handler/common"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/inbound"
)

type Studio struct{ service inbound.Studio }

func NewStudio(s inbound.Studio) *Studio { return &Studio{s} }
func (h *Studio) Browse(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	response.HandleNoBody(c, func(ctx context.Context) (dto.Studio, error) {
		result, err := h.service.Browse(ctx, common.Actor(c, true), c.Query("view"), c.Query("after"))
		return result, common.MapError(ctx, err)
	}, response.CodeRetrieved)
}
func (h *Studio) Execute(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	var cmd dto.DesignCommand
	if !common.Decode(c, &cmd) {
		return
	}
	response.HandleNoBody(c, func(ctx context.Context) (dto.DefinitionSavedResponse, error) {
		err := h.service.Execute(ctx, common.Actor(c, true), cmd)
		return dto.DefinitionSavedResponse{ID: cmd.ID.String()}, common.MapError(ctx, err)
	}, response.CodeUpdated)
}
