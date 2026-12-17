package social

import (
	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain/entity"
)

const FollowType = "astracode.auth.user-followed.v1"
const Source = "astracode/auth-service"

// Follow requires an exact recipient binding and never puts private account
// identifiers or stale handles in a browser-facing reference.
func Follow(fact entity.Fact, data map[string]any) (entity.Effect, bool) {
	target, _ := data["user_id"].(string)
	actor, _ := data["follower_id"].(string)
	recipient, err := uuid.Parse(target)
	if err != nil || recipient == uuid.Nil || recipient.String() != target || fact.Subject != target ||
		fact.Type != FollowType || fact.Source != Source || fact.ID == uuid.Nil {
		return entity.Effect{}, false
	}
	from, err := uuid.Parse(actor)
	if err != nil || from == uuid.Nil || from == recipient || from.String() != actor {
		return entity.Effect{}, false
	}
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(Source+"/"+fact.ID.String()+"/"+target+"/"+string(entity.InApp)))
	return entity.Effect{RecipientID: recipient, TargetID: id, Channel: string(entity.InApp), Kind: entity.UserFollowed, LogicalKey: "follow:" + id.String()}, true
}

const GradeType = "astracode.learning.design-graded.v1"
const LearningSource = "astracode/learning-service"

func DesignGrade(fact entity.Fact, data map[string]any) (entity.Effect, bool) {
	target, _ := data["user_id"].(string)
	recipient, err := uuid.Parse(target)
	if err != nil || recipient == uuid.Nil || recipient.String() != target || fact.Subject != target || fact.Type != GradeType || fact.Source != LearningSource || fact.ID == uuid.Nil || len(data) != 1 {
		return entity.Effect{}, false
	}
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(LearningSource+"/"+fact.ID.String()+"/"+target+"/"+string(entity.InApp)))
	return entity.Effect{RecipientID: recipient, TargetID: id, Channel: string(entity.InApp), Kind: entity.DesignGraded, LogicalKey: "design:" + id.String()}, true
}
