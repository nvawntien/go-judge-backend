package learning

import (
	"context"
	"testing"

	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/domain"
)

func TestTemplatesRequireStaffAndReturnDetachedDrafts(t *testing.T) {
	// No repository is needed: selection never persists or publishes a draft.
	svc := NewService(nil)
	for _, actor := range []domain.Actor{{}, {UserID: "alice", Role: rbac.RoleUser}, {Role: rbac.RoleAdmin}, {UserID: "alice", Role: "unknown"}} {
		drafts, err := svc.Templates(context.Background(), actor)
		wantErr(t, err, domain.ErrForbidden)
		if drafts != nil {
			t.Fatal("unauthorized template content")
		}
	}
	for _, role := range []rbac.Role{rbac.RoleModerator, rbac.RoleAdmin} {
		actor := domain.Actor{UserID: "staff", Role: role}
		drafts, err := svc.Templates(context.Background(), actor)
		must(t, err)
		if len(drafts) == 0 {
			t.Fatal("no drafts")
		}
		original := drafts[0].Nodes[0].Reading
		for _, d := range drafts {
			if d.Published {
				t.Fatal("template published")
			}
			must(t, roadmapFromDefinition(d, actor.UserID).Validate())
		}
		drafts[0].Nodes[0].Reading = "changed"
		fresh, err := svc.Templates(context.Background(), actor)
		must(t, err)
		if fresh[0].Nodes[0].Reading != original {
			t.Fatal("draft shares content")
		}
	}
}
