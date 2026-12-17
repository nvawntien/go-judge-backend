package social

import (
	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain/entity"
	"testing"
)

func TestFollowBindings(t *testing.T) {
	user, actor := uuid.NewString(), uuid.NewString()
	f := entity.Fact{Source: Source, Type: FollowType, ID: uuid.New(), Subject: user}
	for _, d := range []map[string]any{{"user_id": user, "follower_id": user}, {"user_id": actor, "follower_id": user}, {"user_id": user, "follower_id": false}, {"user_id": user, "follower_id": uuid.Nil.String()}} {
		if _, ok := Follow(f, d); ok {
			t.Fatal("invalid relationship delivered")
		}
	}
}
