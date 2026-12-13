package inbox

import (
	"context"
	"math"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	usecase "go-judge-system/services/notification/internal/application/usecase/inbox"
	"go-judge-system/services/notification/internal/domain/auth"
)

// ListUseCase defines the application operation backing listMyNotifications.
type ListUseCase interface {
	List(ctx context.Context, actor auth.Actor, page, limit int) (usecase.ListResult, error)
}

// ListNotificationsHandler handles GET /api/v1/notifications.
type ListNotificationsHandler struct {
	uc      ListUseCase
	resolve VerifierResolver
}

// NewListNotificationsHandler creates a thin HTTP adapter for listing owned notifications.
func NewListNotificationsHandler(uc ListUseCase, resolve VerifierResolver) *ListNotificationsHandler {
	return &ListNotificationsHandler{uc: uc, resolve: resolve}
}

// Handle authenticates the caller, strictly validates pagination query parameters, and returns the inbox page.
func (h *ListNotificationsHandler) Handle(c *gin.Context) {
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
	page, limit, ok := parseListQuery(c)
	if !ok {
		return
	}

	res, err := h.uc.List(c.Request.Context(), actor, page, limit)
	if err != nil {
		handleError(c, err)
		return
	}
	dto, err := projectListResult(res)
	if err != nil {
		handleError(c, err)
		return
	}
	response.Success(c, response.CodeSuccess, dto)
}

func parseListQuery(c *gin.Context) (int, int, bool) {
	page := usecase.DefaultPage
	limit := usecase.DefaultLimit

	rawQuery := ""
	if c.Request.URL != nil {
		rawQuery = c.Request.URL.RawQuery
	}
	if rawQuery == "" {
		return page, limit, true
	}

	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		handleError(c, response.NewAppError(response.CodeBadRequest, "invalid request", err))
		return 0, 0, false
	}

	for key, vals := range values {
		if len(vals) != 1 {
			handleError(c, response.NewAppError(response.CodeBadRequest, "invalid request", nil))
			return 0, 0, false
		}
		switch key {
		case "page":
			parsed, ok := parsePositiveInt(vals[0])
			if !ok {
				handleError(c, response.NewAppError(response.CodeBadRequest, "invalid request", nil))
				return 0, 0, false
			}
			page = parsed
		case "limit":
			parsed, ok := parsePositiveInt(vals[0])
			if !ok || parsed > usecase.MaxLimit {
				handleError(c, response.NewAppError(response.CodeBadRequest, "invalid request", nil))
				return 0, 0, false
			}
			limit = parsed
		default:
			handleError(c, response.NewAppError(response.CodeBadRequest, "invalid request", nil))
			return 0, 0, false
		}
	}

	if int64(page-1) > math.MaxInt64/int64(limit) {
		handleError(c, response.NewAppError(response.CodeBadRequest, "invalid request", nil))
		return 0, 0, false
	}
	return page, limit, true
}

func parsePositiveInt(raw string) (int, bool) {
	if raw == "" || raw[0] < '1' || raw[0] > '9' {
		return 0, false
	}
	for i := 1; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}
