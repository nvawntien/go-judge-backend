package review

import (
	"context"
	"errors"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/response"
	inbound "go-judge-system/services/problem/internal/application/port/inbound/review"
	"go-judge-system/services/problem/internal/domain/moderationdetail"
)

// GetModerationDecisionHandler is selected only in the Community profile.
// Composition must install the existing gateway-trusted/revocation middleware
// and retain private direct-listener containment before this handler is exposed.
type GetModerationDecisionHandler struct {
	usecase inbound.GetModerationDecisionUseCase
}

func NewGetModerationDecisionHandler(u inbound.GetModerationDecisionUseCase) *GetModerationDecisionHandler {
	return &GetModerationDecisionHandler{usecase: u}
}
func (h *GetModerationDecisionHandler) Handle(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	claims, ok := auth.GetClaims(c)
	if !ok {
		response.Error(c, response.CodeUnauthorized, "authentication required")
		return
	}
	actor := moderationdetail.Actor{UserID: claims.UserID, Role: claims.Role, PremiumUntil: claims.PremiumUntil}
	if actor.Validate() != nil {
		response.Error(c, response.CodeUnauthorized, "authentication required")
		return
	}
	if c.Request.URL.RawQuery != "" {
		response.Error(c, response.CodeBadRequest, "invalid request")
		return
	}
	if err := moderatorReadBody(c); err != nil {
		moderationFailure(c, err)
		return
	}
	if !moderationdetail.ValidID(c.Param("review_id")) || !moderationdetail.ValidID(c.Param("decision_id")) {
		response.Error(c, response.CodeBadRequest, "invalid request")
		return
	}
	if h == nil || h.usecase == nil {
		response.Error(c, response.CodeServiceUnavailable, "temporarily unavailable")
		return
	}
	result, err := h.usecase.Get(c.Request.Context(), actor, c.Param("review_id"), c.Param("decision_id"))
	if err != nil {
		switch {
		case errors.Is(err, moderationdetail.ErrInvalid):
			response.Error(c, response.CodeBadRequest, "invalid request")
		case errors.Is(err, moderationdetail.ErrUnauthorized):
			response.Error(c, response.CodeUnauthorized, "authentication required")
		case errors.Is(err, moderationdetail.ErrForbidden):
			response.Error(c, response.CodeForbidden, "forbidden")
		case errors.Is(err, moderationdetail.ErrNotFound):
			response.Error(c, response.CodeNotFound, "review decision not found")
		case errors.Is(err, moderationdetail.ErrUnavailable), errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
			response.Error(c, response.CodeServiceUnavailable, "temporarily unavailable")
		default:
			response.Error(c, response.CodeInternalServer, "internal error")
		}
		return
	}
	if c.Request.Context().Err() != nil {
		response.Error(c, response.CodeServiceUnavailable, "temporarily unavailable")
		return
	}
	response.Success(c, response.CodeSuccess, result)
}
