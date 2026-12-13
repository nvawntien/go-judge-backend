package user

import (
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	"go-judge-system/services/contest/internal/adapter/inbound/http/handler"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
	"strconv"
	"time"
)

type Ratings struct{ Queries *application.RatingQueries }

func (h Ratings) Contest(c *gin.Context) {
	if h.Queries == nil {
		handler.WriteError(c, application.ErrUnavailable)
		return
	}
	app, err := h.Queries.Contest(c.Request.Context(), c.Param("contest_id"))
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	if app == nil {
		response.Success(c, response.CodeRetrieved, gin.H{"contest_id": c.Param("contest_id"), "state": "pending", "application": nil})
		return
	}
	entries := []any{}
	for _, v := range app.Changes {
		entries = append(entries, ratingChangeJSON(v))
	}
	response.Success(c, response.CodeRetrieved, gin.H{"contest_id": app.ContestID, "state": "applied", "application": gin.H{"rating_application_id": app.ID, "rating_input_id": app.RatingInputID, "standings_revision": strconv.FormatInt(app.StandingsRevision, 10), "snapshot_id": app.SnapshotID, "algorithm": app.Algorithm, "applied_at": app.AppliedAt.UTC().Format(time.RFC3339Nano), "entries": entries}})
}
func (h Ratings) Current(c *gin.Context) {
	if h.Queries == nil {
		handler.WriteError(c, application.ErrUnavailable)
		return
	}
	v, err := h.Queries.User(c.Request.Context(), c.Param("user_id"))
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	var updated any
	if !v.UpdatedAt.IsZero() {
		updated = v.UpdatedAt.UTC().Format(time.RFC3339Nano)
	}
	response.Success(c, response.CodeRetrieved, gin.H{"user_id": v.UserID, "rating": v.Rating, "rating_revision": strconv.FormatInt(v.Revision, 10), "updated_at": updated})
}
func (h Ratings) History(c *gin.Context) {
	if h.Queries == nil {
		handler.WriteError(c, application.ErrUnavailable)
		return
	}
	pagination, err := handler.ParsePage(c)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	page, size := pagination.Page, pagination.Size
	rows, total, err := h.Queries.History(c.Request.Context(), c.Param("user_id"), page, size)
	if err != nil {
		handler.WriteError(c, err)
		return
	}
	items := []any{}
	for _, v := range rows {
		items = append(items, gin.H{"contest_id": v.ContestID, "rating_application_id": v.ApplicationID, "rating_input_id": v.RatingInputID, "standings_revision": strconv.FormatInt(v.StandingsRevision, 10), "algorithm": v.Algorithm, "applied_at": v.AppliedAt, "change": ratingChangeJSON(v.Change)})
	}
	response.Success(c, response.CodeRetrieved, gin.H{"items": items, "total": total, "page": page, "page_size": size})
}
func ratingChangeJSON(v domain.RatingChange) gin.H {
	return gin.H{"user_id": v.UserID, "eligible_rank": v.Rank, "old_rating": v.OldRating, "new_rating": v.NewRating, "delta": v.Delta, "rating_revision": strconv.FormatInt(v.UserRevision, 10)}
}
