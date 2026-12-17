package admin

import (
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/response"
	"go-judge-system/services/contest/internal/adapter/inbound/http/handler"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
)

type Handler struct {
	queries        *application.Queries
	management     *application.Management
	results        *application.Results
	protectedReady bool
}

func NewHandler(queries *application.Queries, management *application.Management, results *application.Results, protectedReady bool) *Handler {
	return &Handler{queries: queries, management: management, results: results, protectedReady: protectedReady}
}

type createContestRequest struct {
	ID         string   `json:"contest_id"`
	Title      string   `json:"title"`
	StartsAt   string   `json:"starts_at"`
	ProblemIDs []string `json:"problem_ids"`
}

type editContestRequest struct {
	Title    string  `json:"title"`
	Revision string  `json:"expected_revision"`
	StartsAt *string `json:"starts_at,omitempty"`
}

type scheduleContestRequest struct {
	Revision string `json:"expected_revision"`
}

type listManagedContestsResponse struct {
	Items    []handler.ContestResponse `json:"items"`
	Total    int64                     `json:"total"`
	Page     int                       `json:"page"`
	PageSize int                       `json:"page_size"`
}

func (h *Handler) ListContests(c *gin.Context) {
	page, err := handler.ParsePage(c)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	views, total, err := h.queries.ListAdmin(c.Request.Context(), page.Page, page.Size)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	items := make([]handler.ContestResponse, 0, len(views))
	for _, view := range views {
		items = append(items, handler.ContestView(view, true, h.protectedReady))
	}
	response.Success(c, response.CodeRetrieved, listManagedContestsResponse{
		Items: items, Total: total, Page: page.Page, PageSize: page.Size,
	})
}

func (h *Handler) GetContest(c *gin.Context) {
	h.writeContest(c, c.Param("contest_id"), response.CodeRetrieved)
}

func (h *Handler) CreateContest(c *gin.Context) {
	var req createContestRequest
	if err := handler.DecodeRequest(c, &req); err != nil {
		handler.WriteError(c, application.ErrInvalid)
		return
	}
	start, err := parseUTC(req.StartsAt)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	ids := make([]int64, 0, len(req.ProblemIDs))
	for _, raw := range req.ProblemIDs {
		id, err := parseDecimal(raw, false)
		if err != nil {
			handler.WriteError(c, err)
			return
		}
		ids = append(ids, id)
	}
	claims, _ := auth.GetClaims(c)
	if _, err := h.management.Create(c.Request.Context(), req.ID, req.Title, domain.NewSchedule(start, ids), claims); err != nil {
		handler.WriteError(c, err)
		return
	}
	h.writeContest(c, req.ID, response.CodeCreated)
}

func (h *Handler) EditContest(c *gin.Context) {
	var req editContestRequest
	if err := handler.DecodeRequest(c, &req); err != nil {
		handler.WriteError(c, application.ErrInvalid)
		return
	}
	revision, err := parseDecimal(req.Revision, true)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	var proposed *time.Time
	if req.StartsAt != nil {
		at, err := parseUTC(*req.StartsAt)
		if err != nil {
			handler.WriteError(c, err)
			return
		}
		proposed = &at
	}
	id := c.Param("contest_id")
	claims, _ := auth.GetClaims(c)
	if err := h.management.Edit(c.Request.Context(), id, req.Title, revision, proposed, claims); err != nil {
		handler.WriteError(c, err)
		return
	}
	h.writeContest(c, id, response.CodeUpdated)
}

func (h *Handler) ScheduleContest(c *gin.Context) {
	var req scheduleContestRequest
	if err := handler.DecodeRequest(c, &req); err != nil {
		handler.WriteError(c, application.ErrInvalid)
		return
	}
	revision, err := parseDecimal(req.Revision, true)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	id := c.Param("contest_id")
	claims, _ := auth.GetClaims(c)
	if _, err := h.management.Schedule(c.Request.Context(), id, revision, claims); err != nil {
		handler.WriteError(c, err)
		return
	}
	h.writeContest(c, id, response.CodeUpdated)
}

func (h *Handler) writeContest(c *gin.Context, id string, code int) {
	view, err := h.queries.Detail(c.Request.Context(), id, true)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	response.Success(c, code, handler.ContestView(view, true, h.protectedReady))
}

func parseUTC(raw string) (time.Time, error) {
	at, err := time.Parse(time.RFC3339Nano, raw)
	if err != nil || !strings.HasSuffix(raw, "Z") {
		return time.Time{}, application.ErrInvalid
	}
	return at, nil
}

func parseDecimal(raw string, allowZero bool) (int64, error) {
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 || (!allowZero && n == 0) || strconv.FormatInt(n, 10) != raw {
		return 0, application.ErrInvalid
	}
	return n, nil
}
