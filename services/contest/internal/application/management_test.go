package application

import (
	"context"
	"errors"
	"testing"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/contest/internal/domain"
)

func TestManagementRequiresAdminBeforePersistenceOrDependencyAccess(t *testing.T) {
	manager := NewManagement(nil, nil, nil)
	for _, role := range []rbac.Role{rbac.RoleUser, rbac.RoleModerator, rbac.Role("unknown"), rbac.Role("")} {
		if _, err := manager.Create(context.Background(), coreContestID, "Round", domain.Schedule{}, auth.Claims{UserID: coreContestID, Role: role}); !errors.Is(err, ErrForbidden) {
			t.Fatalf("create role %q: %v", role, err)
		}
		if err := manager.Edit(context.Background(), coreContestID, "Round", 0, nil, auth.Claims{UserID: coreContestID, Role: role}); !errors.Is(err, ErrForbidden) {
			t.Fatalf("edit role %q: %v", role, err)
		}
		if _, err := manager.Schedule(context.Background(), coreContestID, 0, auth.Claims{UserID: coreContestID, Role: role}); !errors.Is(err, ErrForbidden) {
			t.Fatalf("schedule role %q: %v", role, err)
		}
	}
}
