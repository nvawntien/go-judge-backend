package inbox_test

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/testkit"
	"testing"
	"time"
)

func TestFoundationInboxProbe(t *testing.T) {
	a := testkit.Actor()
	r := new(testkit.Revocations)
	now := time.Unix(200, 0)
	if err := a.Check(context.Background(), now, r); err != nil {
		t.Fatal(err)
	}
	if !a.Visible(a.UserID, "precheck_failed") || a.Visible(uuid.New(), "precheck_failed") || a.Visible(a.UserID, "moderator_digest") {
		t.Fatal("owner/role predicate")
	}
	a.Role = auth.Moderator
	if !a.Visible(a.UserID, "moderator_digest") || a.Visible(uuid.New(), "moderator_digest") {
		t.Fatal("staff owner override")
	}
	r.Set(150, false)
	if a.Check(context.Background(), now, r) == nil {
		t.Fatal("logout-all")
	}
	r.Set(0, true)
	if a.Check(context.Background(), now, r) == nil {
		t.Fatal("revocation outage")
	}
}
