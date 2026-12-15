package user

import (
	"context"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/response"
	"go-judge-system/services/learning/internal/adapter/inbound/http/handler/common"
	"go-judge-system/services/learning/internal/application/port/inbound"
)

type Achievements struct{ reader inbound.AchievementReader }
type summary struct {
	XP      int64 `json:"xp"`
	Level   int64 `json:"level"`
	Current int   `json:"current_streak"`
	Longest int   `json:"longest_streak"`
}

func NewAchievements(r inbound.AchievementReader) *Achievements { return &Achievements{r} }
func (h *Achievements) Read(c *gin.Context) {
	actor := common.Actor(c, true)
	response.HandleNoBody(c, func(ctx context.Context) (summary, error) {
		a, err := h.reader.ReadAchievements(ctx, actor)
		return summary{a.XP, a.Level, a.Current, a.Longest}, common.MapError(ctx, err)
	}, response.CodeRetrieved)
}
