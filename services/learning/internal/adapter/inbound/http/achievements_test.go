package http

import (
	"context"
	"encoding/json"
	"go-judge-system/pkg/auth"
	adminhandler "go-judge-system/services/learning/internal/adapter/inbound/http/handler/admin"
	userhandler "go-judge-system/services/learning/internal/adapter/inbound/http/handler/user"
	"go-judge-system/services/learning/internal/domain"
	"go.uber.org/zap"
	"testing"
	"time"
)

type actorProbe struct{ actor string }

func (p *actorProbe) ReadAchievements(_ context.Context, a domain.Actor) (domain.Achievements, error) {
	p.actor = a.UserID
	return domain.Achievements{XP: 123, Level: 2, Current: 1, Longest: 4}, nil
}
func TestAchievementsArePrivateAndActorBound(t *testing.T) {
	svc, _ := fixture()
	const path = "/api/v1/me/learning/achievements"
	for _, claims := range []auth.Claims{{}, user("learner")} {
		probe := new(actorProbe)
		r := NewActivityRouter(userhandler.NewHandler(svc, time.Now), adminhandler.NewHandler(svc, time.Now), userhandler.NewAchievements(probe), nil, verified(claims), zap.NewNop(), nil)
		w := send(r, "GET", path+"?user_id=spoof", "")
		if probe.actor != claims.UserID {
			t.Fatal("unverified actor")
		}
		if claims.UserID == "" {
			status(t, w, 401)
			continue
		}
		status(t, w, 200)
		var response struct {
			Data map[string]int `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || len(response.Data) != 4 || response.Data["xp"] != 123 || response.Data["level"] != 2 || response.Data["current_streak"] != 1 || response.Data["longest_streak"] != 4 {
			t.Fatal("unexpected achievement payload")
		}
	}
}
