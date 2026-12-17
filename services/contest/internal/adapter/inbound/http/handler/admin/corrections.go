package admin

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/response"
	"go-judge-system/services/contest/internal/adapter/inbound/http/handler"
	"go-judge-system/services/contest/internal/domain"
)

type correctionsResponse struct {
	Items    []correctionItem `json:"items"`
	Total    int64            `json:"total"`
	Page     int              `json:"page"`
	PageSize int              `json:"page_size"`
}

type correctionItem struct {
	ID                string  `json:"correction_id"`
	Status            string  `json:"status"`
	Kind              string  `json:"kind"`
	StandingsRevision string  `json:"standings_revision"`
	SnapshotID        string  `json:"snapshot_id"`
	RatingInputID     string  `json:"rating_input_id"`
	EventID           *string `json:"event_id"`
	OperationID       *string `json:"operation_id"`
}

func (h *Handler) ListCorrections(c *gin.Context) {
	page, err := handler.ParsePage(c)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	claims, _ := auth.GetClaims(c)
	rows, total, err := h.results.Corrections(c.Request.Context(), c.Param("contest_id"), claims, page.Page, page.Size)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	items := make([]correctionItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, mapCorrection(row))
	}
	response.Success(c, response.CodeRetrieved, correctionsResponse{
		Items: items, Total: total, Page: page.Page, PageSize: page.Size,
	})
}

func mapCorrection(row domain.ResultCorrection) correctionItem {
	item := correctionItem{
		ID:                row.ID,
		Status:            row.Status,
		Kind:              row.Kind,
		StandingsRevision: strconv.FormatInt(row.StandingsRevision, 10),
		SnapshotID:        row.SnapshotID,
		RatingInputID:     row.RatingInputID,
	}
	if row.Fact != nil {
		item.EventID = &row.Fact.ID
		item.OperationID = &row.Fact.Binding.OperationID
	}
	if row.Observation != nil {
		item.OperationID = &row.Observation.Binding.OperationID
	}
	return item
}
