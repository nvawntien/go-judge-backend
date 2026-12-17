package domain

import (
	"github.com/google/uuid"
	"go-judge-system/pkg/moderation"
	"go-judge-system/pkg/rbac"
	"testing"
	"time"
)

func TestAccess(t *testing.T) {
	now := time.Unix(100, 0)
	user := Actor{uuid.NewString(), rbac.RoleUser, now.Add(time.Second)}
	staff := Actor{uuid.NewString(), rbac.RoleAdmin, time.Time{}}
	d := Draft{"Interview", "Public teaser", "Private notes", []string{"dsa", "company-acme"}}
	if premium, e := d.Admit(user, now); !premium || e != nil {
		t.Fatal(e)
	}
	for _, actor := range []Actor{staff, {}, user} {
		if _, e := d.Admit(actor, user.PremiumUntil); e != ErrDenied {
			t.Fatal("unauthorized writer")
		}
	}
	p := Post{ID: uuid.NewString(), Author: user.ID, State: moderation.Pending, Premium: true}
	if p.Published() || p.Full(user, now) || p.Claim(staff) != nil {
		t.Fatal("pending")
	}
	p.State = moderation.Claimed
	p.Reviewer = staff.ID
	decision := moderation.Decision{ID: uuid.NewString(), Type: "approved"}
	if p.Decide(staff, decision) != nil || p.Decide(user, decision) == nil {
		t.Fatal("decision")
	}
	p.State = moderation.Decided
	p.Decision = "approved"
	if !p.Full(user, now) || p.Full(user, user.PremiumUntil) || p.Full(Actor{}, now) || p.Revise(user) == nil {
		t.Fatal("access")
	}
	if p.Hide(staff) != nil {
		t.Fatal("hide")
	}
	p.Hidden = true
	if p.Full(user, now) || p.Interact(user, now) == nil {
		t.Fatal("hidden")
	}
}
func TestOneLevelAndReportedRemoval(t *testing.T) {
	actor := Actor{ID: uuid.NewString(), Role: rbac.RoleModerator}
	p := Post{ID: uuid.NewString(), Author: actor.ID, State: moderation.Decided, Decision: "approved"}
	parent := Comment{ID: uuid.NewString(), PostID: p.ID}
	if p.Comment(actor, time.Now(), "reply", &parent) != nil || parent.Remove(actor) == nil {
		t.Fatal("root")
	}
	parent.ParentID = uuid.NewString()
	parent.Reported = true
	if p.Comment(actor, time.Now(), "nested", &parent) == nil || parent.Remove(actor) != nil {
		t.Fatal("reply")
	}
	p.State = moderation.Pending
	if p.Claim(actor) == nil {
		t.Fatal("self review")
	}
}
