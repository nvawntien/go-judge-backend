package user

import (
	"github.com/gin-gonic/gin"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/response"
	"go-judge-system/services/contest/internal/adapter/inbound/http/handler"
	"go-judge-system/services/contest/internal/application"
)

type Handler struct {
	queries        *application.Queries
	core           *application.Core
	results        *application.Results
	protectedReady bool
}

func NewHandler(queries *application.Queries, core *application.Core, results *application.Results, protectedReady bool) *Handler {
	return &Handler{queries: queries, core: core, results: results, protectedReady: protectedReady}
}

type listContestsResponse struct {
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
	views, total, err := h.queries.List(c.Request.Context(), page.Page, page.Size)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	items := make([]handler.ContestResponse, 0, len(views))
	for _, view := range views {
		items = append(items, handler.ContestView(view, false, h.protectedReady))
	}
	response.Success(c, response.CodeRetrieved, listContestsResponse{
		Items: items, Total: total, Page: page.Page, PageSize: page.Size,
	})
}

func (h *Handler) GetContest(c *gin.Context) {
	view, err := h.queries.Detail(c.Request.Context(), c.Param("contest_id"), false)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	response.Success(c, response.CodeRetrieved, handler.ContestView(view, false, h.protectedReady))
}

type registerRequest struct{}

type registrationResponse struct {
	Registered     bool    `json:"registered"`
	RegistrationID *string `json:"registration_id"`
}

func (h *Handler) GetRegistration(c *gin.Context) {
	claims, _ := auth.GetClaims(c)
	registration, err := h.queries.Registration(c.Request.Context(), c.Param("contest_id"), claims.UserID)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	var result registrationResponse
	if registration != nil {
		result = registrationResponse{Registered: true, RegistrationID: &registration.ID}
	}
	response.Success(c, response.CodeRetrieved, result)
}

func (h *Handler) Register(c *gin.Context) {
	var req registerRequest
	if err := handler.DecodeRequest(c, &req); err != nil {
		handler.WriteError(c, application.ErrInvalid)
		return
	}
	claims, _ := auth.GetClaims(c)
	registration, err := h.core.Register(c.Request.Context(), c.Param("contest_id"), claims.UserID)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	response.Success(c, response.CodeCreated, registrationResponse{Registered: true, RegistrationID: &registration.ID})
}
