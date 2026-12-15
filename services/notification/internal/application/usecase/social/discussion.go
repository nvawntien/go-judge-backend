package social

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

const DiscussionSource = "astracode/discussion-service"
const Published = "astracode.discussion.published.v1"

func DiscussionKind(typ string) entity.Kind {
	switch typ {
	case "astracode.discussion.approved.v1":
		return entity.DiscussionApproved
	case "astracode.discussion.changes-requested.v1":
		return entity.DiscussionChangesRequested
	case "astracode.discussion.rejected.v1":
		return entity.DiscussionRejected
	case "astracode.discussion.published.v1":
		return entity.DiscussionPublished
	case "astracode.discussion.liked.v1":
		return entity.DiscussionLiked
	case "astracode.discussion.commented.v1":
		return entity.DiscussionCommented
	case "astracode.discussion.replied.v1":
		return entity.DiscussionReplied
	}
	return ""
}

// Discussion creates an opaque recipient-specific target without carrying
// post identifiers, review feedback or author information into the Inbox.
func Discussion(f entity.Fact, recipient uuid.UUID) (entity.Effect, bool) {
	kind := DiscussionKind(f.Type)
	post, err := uuid.Parse(f.Subject)
	if kind == "" || f.Source != DiscussionSource || f.ID == uuid.Nil || recipient == uuid.Nil || err != nil || post == uuid.Nil || post.String() != f.Subject {
		return entity.Effect{}, false
	}
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte(f.Source+"/"+f.ID.String()+"/"+recipient.String()+"/"+string(entity.InApp)))
	return entity.Effect{RecipientID: recipient, TargetID: id, Kind: kind, Channel: string(entity.InApp), LogicalKey: "discussion:" + id.String()}, true
}

func PlanDiscussion(ctx context.Context, audience outbound.Audience, f entity.Fact, data map[string]any) ([]entity.Effect, error) {
	owner, _ := data["user_id"].(string)
	id, err := uuid.Parse(owner)
	if err != nil || id == uuid.Nil || owner != id.String() || data["post_id"] != f.Subject || f.OccurredAt.IsZero() {
		return nil, domain.ErrConflict
	}
	if _, ok := Discussion(f, id); !ok {
		return nil, domain.ErrConflict
	}
	recipients := []uuid.UUID{id}
	if f.Type == Published {
		if audience == nil {
			return nil, domain.ErrUnavailable
		}
		recipients, err = audience.Followers(ctx, id, f.OccurredAt)
		if err != nil || len(recipients) > 1000 {
			return nil, domain.ErrUnavailable
		}
	}
	effects := make([]entity.Effect, 0, len(recipients))
	seen := make(map[uuid.UUID]bool, len(recipients))
	for _, r := range recipients {
		effect, ok := Discussion(f, r)
		if !ok || seen[r] || f.Type == Published && r == id {
			return nil, domain.ErrConflict
		}
		seen[r] = true
		effects = append(effects, effect)
	}
	return effects, nil
}
