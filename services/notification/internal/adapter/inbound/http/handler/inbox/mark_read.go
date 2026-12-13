package inbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go-judge-system/pkg/response"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
)

const maxMarkReadBodyBytes = 4096

// MarkReadUseCase defines the application operation backing markMyNotificationRead.
type MarkReadUseCase interface {
	MarkRead(ctx context.Context, actor auth.Actor, notificationID uuid.UUID, isRead bool) (entity.ReadState, error)
}

// MarkReadHandler handles PATCH /api/v1/notifications/:notification_id/read.
type MarkReadHandler struct {
	uc      MarkReadUseCase
	resolve VerifierResolver
}

// NewMarkReadHandler creates a thin HTTP adapter for idempotently marking a notification read.
func NewMarkReadHandler(uc MarkReadUseCase, resolve VerifierResolver) *MarkReadHandler {
	return &MarkReadHandler{uc: uc, resolve: resolve}
}

// Handle authenticates the caller, validates canonical notification_id and {is_read:true}, and returns ReadState.
func (h *MarkReadHandler) Handle(c *gin.Context) {
	if h == nil {
		handleNilHandler(c)
		return
	}
	actor, ok := prepareRequest(c, h.uc != nil, h.resolve)
	if !ok {
		return
	}
	if !rejectAnyQuery(c) {
		return
	}
	notificationID, ok := parseCanonicalUUIDParam(c, "notification_id")
	if !ok {
		return
	}
	if !parseMarkReadBody(c) {
		return
	}

	state, err := h.uc.MarkRead(c.Request.Context(), actor, notificationID, true)
	if err != nil {
		handleError(c, err)
		return
	}
	dto, err := projectReadState(state)
	if err != nil {
		handleError(c, err)
		return
	}
	response.Success(c, response.CodeSuccess, dto)
}

func parseCanonicalUUIDParam(c *gin.Context, param string) (uuid.UUID, bool) {
	raw := c.Param(param)
	id, err := uuid.Parse(raw)
	if err != nil || id == uuid.Nil || id.String() != raw {
		handleError(c, response.NewAppError(response.CodeInvalidID, "invalid notification id", err))
		return uuid.Nil, false
	}
	return id, true
}

func parseMarkReadBody(c *gin.Context) bool {
	if c.Request.Body == nil {
		handleError(c, response.NewAppError(response.CodeParamInvalid, "invalid request payload", nil))
		return false
	}
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, maxMarkReadBodyBytes+1))
	if err != nil || len(raw) > maxMarkReadBodyBytes {
		handleError(c, response.NewAppError(response.CodeParamInvalid, "invalid request payload", err))
		return false
	}
	if !parseStrictMarkReadJSON(raw) {
		handleError(c, response.NewAppError(response.CodeParamInvalid, "invalid request payload", nil))
		return false
	}
	return true
}

func parseStrictMarkReadJSON(raw []byte) bool {
	dec := json.NewDecoder(bytes.NewReader(raw))

	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return false
	}
	if !dec.More() {
		return false
	}

	keyTok, err := dec.Token()
	if err != nil {
		return false
	}
	key, ok := keyTok.(string)
	if !ok || key != "is_read" {
		return false
	}

	valTok, err := dec.Token()
	if err != nil {
		return false
	}
	isRead, ok := valTok.(bool)
	if !ok || !isRead {
		return false
	}

	endTok, err := dec.Token()
	if err != nil || endTok != json.Delim('}') {
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return false
	}
	return true
}
