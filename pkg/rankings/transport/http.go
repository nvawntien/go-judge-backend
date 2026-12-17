// Package transport exposes the score owners' shared read contract.
package transport

import (
	"context"
	"net/url"
	"strconv"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rankings"
	"go-judge-system/pkg/response"
)

type Reader interface {
	Read(context.Context, rankings.Metric, int, string) (rankings.Page, error)
}

func Register(public, private *gin.RouterGroup, reader Reader, metrics ...rankings.Metric) {
	for _, m := range metrics {
		public.GET("/leaderboards/"+string(m), handle(reader, m, false))
		private.GET("/leaderboards/"+string(m), handle(reader, m, true))
	}
}
func handle(reader Reader, m rankings.Metric, private bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		var actor string
		if private {
			claims, ok := auth.GetClaims(c)
			if !ok || !rankings.ValidID(claims.UserID) {
				response.Error(c, response.CodeUnauthorized, "authentication required")
				return
			}
			actor = claims.UserID
		}
		q, err := url.ParseQuery(c.Request.URL.RawQuery)
		page := 1
		if err != nil || len(q) > 1 || len(q) == 1 && len(q["page"]) != 1 {
			response.Error(c, response.CodeBadRequest, "invalid query")
			return
		}
		if len(q) != 0 {
			page, err = strconv.Atoi(q.Get("page"))
			if err != nil || page < 1 || page > rankings.MaxCandidates/rankings.Size || strconv.Itoa(page) != q.Get("page") {
				response.Error(c, response.CodeBadRequest, "invalid page")
				return
			}
		}
		out, err := reader.Read(c.Request.Context(), m, page, actor)
		if err != nil {
			response.Error(c, response.CodeServiceUnavailable, "ranking unavailable")
			return
		}
		response.Success(c, response.CodeSuccess, out)
	}
}
