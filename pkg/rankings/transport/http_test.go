package transport

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rankings"
)

type reader struct{ actor string }

func (r *reader) Read(_ context.Context, _ rankings.Metric, page int, actor string) (rankings.Page, error) {
	r.actor = actor
	return rankings.Page{Page: page, Items: []rankings.Entry{}}, nil
}
func TestTrustedClaimsAndQuery(t *testing.T) {
	const id = "11111111-1111-4111-8111-111111111111"
	r := gin.New()
	board := new(reader)
	r.Use(func(c *gin.Context) {
		if c.GetHeader("Test-Verified") == "yes" {
			auth.SetClaims(c, auth.Claims{UserID: id})
		}
	})
	Register(r.Group(""), r.Group("/me"), board, rankings.XP)
	for _, v := range []struct {
		path     string
		verified bool
		code     int
		actor    string
	}{
		{"/leaderboards/xp", true, 200, ""},
		{"/me/leaderboards/xp", false, 401, ""},
		{"/me/leaderboards/xp?page=2", true, 200, id},
		{"/leaderboards/xp?page=1&page=2", false, 400, ""},
		{"/leaderboards/xp?page=501", false, 400, ""},
		{"/leaderboards/xp?user_id=" + id, false, 400, ""},
	} {
		board.actor = ""
		req := httptest.NewRequest("GET", v.path, nil)
		req.Header.Set("X-User-Id", id)
		if v.verified {
			req.Header.Set("Test-Verified", "yes")
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != v.code || board.actor != v.actor || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal(v.path, w.Code)
		}
	}
}
