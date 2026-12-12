package moderation

import (
	"github.com/google/uuid"

	"go-judge-system/services/notification/internal/domain/entity"
)

// PlanAuthorOutcome maps a fact and payload accepted by the Foundation decoder.
// A selected fact with an empty plan still belongs to moderation.
func PlanAuthorOutcome(fact entity.Fact, data map[string]any) (effects []entity.Effect, selected bool) {
	var kind entity.Kind
	var reference entity.Reference
	switch fact.Type {
	case "astracode.problem.pre-check-completed.v1":
		if data["outcome"] != "failed" {
			return nil, true
		}
		kind = entity.PrecheckFailed
	case "astracode.problem.moderation-decided.v1":
		switch data["decision"] {
		case "approved":
			kind = entity.ModerationApproved
		case "changes_requested":
			kind = entity.ModerationChangesRequested
		case "rejected":
			kind = entity.ModerationRejected
			reference.ReasonCategory = data["reason_category"].(string)
		default:
			return nil, false
		}
		reference.DecisionID = uuid.MustParse(data["decision_id"].(string))
	default:
		return nil, false
	}

	reference.ContentKind = data["content_kind"].(string)
	reference.Subject = fact.Subject
	reference.ReviewID = uuid.MustParse(data["review_id"].(string))
	recipient := uuid.MustParse(data["user_id"].(string))
	channel := string(entity.InApp)

	// Derive the target from the fact-effect identity so transport replays plan the same item.
	identity := fact.Source + "/" + fact.ID.String() + "/" + recipient.String() + "/" + channel
	target := uuid.NewSHA1(uuid.NameSpaceOID, []byte(identity))
	return []entity.Effect{{
		RecipientID: recipient,
		TargetID:    target,
		Channel:     channel,
		Kind:        kind,
		Reference:   reference,
		LogicalKey:  "moderation:" + target.String(),
	}}, true
}
