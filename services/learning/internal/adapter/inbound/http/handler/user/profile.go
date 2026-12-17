package user

import (
	"context"
	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	"go-judge-system/services/learning/internal/adapter/inbound/http/handler/common"
	"go-judge-system/services/learning/internal/application/port/inbound"
)

type ProfileActivity struct{ reader inbound.ProfileReader }

func NewProfileActivity(reader inbound.ProfileReader) *ProfileActivity {
	return &ProfileActivity{reader}
}

type profileDay struct {
	Date     string `json:"date"`
	Problems int64  `json:"problems"`
	Quizzes  int64  `json:"quizzes"`
	Contests int64  `json:"contests"`
}
type solvedTag struct {
	Slug  string `json:"slug"`
	Name  string `json:"name"`
	Count int64  `json:"solved"`
}
type profileBreakdown struct {
	Easy   int          `json:"easy"`
	Medium int          `json:"medium"`
	Hard   int          `json:"hard"`
	Days   []profileDay `json:"days"`
	Tags   []solvedTag  `json:"tags"`
}

func (h *ProfileActivity) Read(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	actor := common.Actor(c, true)
	response.HandleNoBody(c, func(ctx context.Context) (profileBreakdown, error) {
		p, err := h.reader.Profile(ctx, actor)
		if err != nil {
			return profileBreakdown{}, common.MapError(ctx, err)
		}
		out := profileBreakdown{p.Easy, p.Medium, p.Hard, make([]profileDay, len(p.Days)), make([]solvedTag, len(p.Tags))}
		for i, d := range p.Days {
			out.Days[i] = profileDay(d)
		}
		for i, t := range p.Tags {
			out.Tags[i] = solvedTag{t.Slug, t.Name, t.Solved}
		}
		return out, nil
	}, response.CodeRetrieved)
}
