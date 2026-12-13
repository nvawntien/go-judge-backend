package inbox

import (
	"context"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	usecase "go-judge-system/services/notification/internal/application/usecase/inbox"
	"go-judge-system/services/notification/internal/domain/auth"
)

// CountUnreadUseCase defines the application operation backing getMyNotificationUnreadCount.
type CountUnreadUseCase interface {
	CountUnread(ctx context.Context, actor auth.Actor) (usecase.UnreadCountResult, error)
}

// GetUnreadCountHandler handles GET /api/v1/notifications/unread-count.
type GetUnreadCountHandler struct {
	uc      CountUnreadUseCase
	resolve VerifierResolver
}

// NewGetUnreadCountHandler creates a thin HTTP adapter for reading the owned unread count snapshot.
func NewGetUnreadCountHandler(uc CountUnreadUseCase, resolve VerifierResolver) *GetUnreadCountHandler {
	return &GetUnreadCountHandler{uc: uc, resolve: resolve}
}

// Handle authenticates the caller, rejects unexpected body or query parameters, and returns the unread count.
func (h *GetUnreadCountHandler) Handle(c *gin.Context) {
	if h == nil {
		handleNilHandler(c)
		return
	}
	actor, ok := prepareRequest(c, h.uc != nil, h.resolve)
	if !ok {
		return
	}
	if !rejectNonEmptyBody(c) {
		return
	}
	if !rejectAnyQuery(c) {
		return
	}

	res, err := h.uc.CountUnread(c.Request.Context(), actor)
	if err != nil {
		handleError(c, err)
		return
	}
	dto, err := projectUnreadCount(res)
	if err != nil {
		handleError(c, err)
		return
	}
	response.Success(c, response.CodeSuccess, dto)
}
