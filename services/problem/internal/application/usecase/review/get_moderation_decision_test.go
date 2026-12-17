package review

import (
	"context"
	"errors"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/domain/moderationdetail"
	"testing"
	"time"
)

const detailActor = "55555555-5555-4555-8555-555555555555"
const detailForeign = "66666666-6666-4666-8666-666666666666"

func detailRecord() moderationdetail.Record {
	reason := "private <plain> reason"
	return moderationdetail.Record{ReviewID: "11111111-1111-4111-8111-111111111111", DecisionID: "22222222-2222-4222-8222-222222222222", ContentID: "33333333-3333-4333-8333-333333333333", RevisionID: "44444444-4444-4444-8444-444444444444", Kind: "problem", Subject: "9223372036854775807", Decision: "rejected", Category: "quality", Reason: &reason, DecidedAt: time.Date(2026, 12, 10, 2, 0, 0, 123, time.UTC), AuthorID: detailActor, Track: "dsa", Hidden: true}
}

type detailReadFunc func(context.Context, string, string) (moderationdetail.Record, error)

func (f detailReadFunc) Read(ctx context.Context, r, d string) (moderationdetail.Record, error) {
	return f(ctx, r, d)
}

type detailAccessFunc func(context.Context, moderationdetail.Actor, moderationdetail.Subject) (moderationdetail.Access, error)

func (f detailAccessFunc) Evaluate(ctx context.Context, a moderationdetail.Actor, s moderationdetail.Subject) (moderationdetail.Access, error) {
	return f(ctx, a, s)
}

func TestModerationDecisionAuthorizationMatrix(t *testing.T) {
	type test struct {
		actor    moderationdetail.Actor
		change   func(*moderationdetail.Record)
		access   moderationdetail.Access
		expected error
	}
	owner := moderationdetail.Actor{UserID: detailActor, Role: rbac.RoleUser}
	staff := moderationdetail.Actor{UserID: detailForeign, Role: rbac.RoleModerator}
	allow := moderationdetail.Access{StaffAuthorized: true, Visible: true, TrackAllowed: true}
	cases := map[string]test{
		"owner hidden allowed": {owner, nil, allow, nil},
		"quiz owner":           {owner, func(r *moderationdetail.Record) { r.Kind = "quiz"; r.Subject = r.ContentID }, allow, nil},
		"staff allowed":        {staff, nil, allow, nil},
		"admin allowed":        {moderationdetail.Actor{UserID: detailForeign, Role: rbac.RoleAdmin}, nil, allow, nil},
		"foreign user":         {moderationdetail.Actor{UserID: detailForeign, Role: rbac.RoleUser}, nil, allow, moderationdetail.ErrNotFound},
		"former author":        {owner, func(r *moderationdetail.Record) { r.AuthorID = detailForeign }, allow, moderationdetail.ErrNotFound},
		"revoked staff":        {staff, nil, moderationdetail.Access{Visible: true, TrackAllowed: true}, moderationdetail.ErrNotFound},
		"invisible owner":      {owner, nil, moderationdetail.Access{TrackAllowed: true}, moderationdetail.ErrNotFound},
		"invisible staff":      {staff, nil, moderationdetail.Access{StaffAuthorized: true, TrackAllowed: true}, moderationdetail.ErrNotFound},
		"track denied owner":   {owner, func(r *moderationdetail.Record) { r.Track = "beyond-leetcode" }, moderationdetail.Access{Visible: true}, moderationdetail.ErrForbidden},
		"track denied staff":   {staff, nil, moderationdetail.Access{Visible: true, StaffAuthorized: true}, moderationdetail.ErrNotFound},
		"reserved track":       {owner, func(r *moderationdetail.Record) { r.Track = "system-design" }, allow, moderationdetail.ErrUnavailable},
		"unknown track":        {owner, func(r *moderationdetail.Record) { r.Track = "" }, allow, moderationdetail.ErrUnavailable},
		"deleted":              {owner, func(r *moderationdetail.Record) { r.Deleted = true }, allow, moderationdetail.ErrNotFound},
		"wrong review":         {owner, func(r *moderationdetail.Record) { r.ReviewID = r.ContentID }, allow, moderationdetail.ErrUnavailable},
		"wrong decision":       {owner, func(r *moderationdetail.Record) { r.DecisionID = r.ContentID }, allow, moderationdetail.ErrUnavailable},
		"malformed content":    {owner, func(r *moderationdetail.Record) { r.Subject = "01" }, allow, moderationdetail.ErrUnavailable},
		"malformed revision":   {owner, func(r *moderationdetail.Record) { r.RevisionID = "" }, allow, moderationdetail.ErrUnavailable},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			r := detailRecord()
			reviewID, decisionID := r.ReviewID, r.DecisionID
			if tc.change != nil {
				tc.change(&r)
			}
			accessCalled := false
			u := NewGetModerationDecision(detailReadFunc(func(context.Context, string, string) (moderationdetail.Record, error) { return r, nil }), detailAccessFunc(func(_ context.Context, a moderationdetail.Actor, s moderationdetail.Subject) (moderationdetail.Access, error) {
				accessCalled = true
				if a != tc.actor || s.ContentID != r.ContentID || s.Subject != r.Subject || s.AuthorID != r.AuthorID || s.Track != r.Track || s.Hidden != r.Hidden {
					t.Fatal("access binding lost")
				}
				return tc.access, nil
			}))
			got, err := u.Get(context.Background(), tc.actor, reviewID, decisionID)
			if !errors.Is(err, tc.expected) {
				t.Fatalf("got %v want %v", err, tc.expected)
			}
			if err == nil && (!accessCalled || got.Subject != r.Subject || got.Reason == nil || *got.Reason != *r.Reason || got.DecidedAt != "2026-12-10T02:00:00.000000123Z") {
				t.Fatal("minimized immutable response lost")
			}
			if err != nil && got.ReviewID != "" {
				t.Fatal("private response returned on failure")
			}
		})
	}
}

func TestModerationDecisionNoCachedAuthority(t *testing.T) {
	r := detailRecord()
	reads, checks := 0, 0
	u := NewGetModerationDecision(detailReadFunc(func(context.Context, string, string) (moderationdetail.Record, error) { reads++; return r, nil }), detailAccessFunc(func(context.Context, moderationdetail.Actor, moderationdetail.Subject) (moderationdetail.Access, error) {
		checks++
		return moderationdetail.Access{Visible: true, TrackAllowed: true}, nil
	}))
	a := moderationdetail.Actor{UserID: detailActor, Role: rbac.RoleUser}
	first, err := u.Get(context.Background(), a, r.ReviewID, r.DecisionID)
	if err != nil {
		t.Fatal(err)
	}
	again, err := u.Get(context.Background(), a, r.ReviewID, r.DecisionID)
	if err != nil || first.DecidedAt != again.DecidedAt || *first.Reason != *again.Reason {
		t.Fatal("history changed")
	}
	r.AuthorID = detailForeign
	if _, err = u.Get(context.Background(), a, r.ReviewID, r.DecisionID); err != moderationdetail.ErrNotFound {
		t.Fatalf("former author: %v", err)
	}
	if reads != 3 || checks != 2 {
		t.Fatalf("reads/checks %d/%d", reads, checks)
	}
}

func TestModerationDecisionUnavailableAndFinalCancellation(t *testing.T) {
	r := detailRecord()
	a := moderationdetail.Actor{UserID: detailActor, Role: rbac.RoleUser}
	repo := detailReadFunc(func(context.Context, string, string) (moderationdetail.Record, error) { return r, nil })
	for _, policy := range []interface{}{nil, UnavailableModerationDetailAccess{}} {
		u := NewGetModerationDecision(repo, nil)
		if policy != nil {
			u = NewGetModerationDecision(repo, UnavailableModerationDetailAccess{})
		}
		if _, err := u.Get(context.Background(), a, r.ReviewID, r.DecisionID); err != moderationdetail.ErrUnavailable {
			t.Fatalf("missing authority: %v", err)
		}
	}
	u := NewGetModerationDecision(detailReadFunc(func(context.Context, string, string) (moderationdetail.Record, error) {
		return moderationdetail.Record{}, errors.New("private driver error")
	}), nil)
	if _, err := u.Get(context.Background(), a, r.ReviewID, r.DecisionID); err != moderationdetail.ErrUnavailable {
		t.Fatalf("storage: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	u = NewGetModerationDecision(repo, detailAccessFunc(func(context.Context, moderationdetail.Actor, moderationdetail.Subject) (moderationdetail.Access, error) {
		cancel()
		return moderationdetail.Access{Visible: true, TrackAllowed: true}, nil
	}))
	if got, err := u.Get(ctx, a, r.ReviewID, r.DecisionID); !errors.Is(err, context.Canceled) || got.ReviewID != "" {
		t.Fatalf("late success: %v", err)
	}
	if _, err := u.Get(context.Background(), a, "bad", r.DecisionID); err != moderationdetail.ErrInvalid {
		t.Fatalf("invalid: %v", err)
	}
	if _, err := u.Get(context.Background(), moderationdetail.Actor{}, r.ReviewID, r.DecisionID); err != moderationdetail.ErrUnauthorized {
		t.Fatalf("actor: %v", err)
	}
}

func TestCurrentDecisionPolicyRechecksVisibilityAndTrack(t *testing.T) {
	r := detailRecord()
	r.Kind = "quiz"
	r.Subject = "77777777-7777-4777-8777-777777777777"
	r.Hidden = false
	service := NewGetModerationDecision(detailReadFunc(func(context.Context, string, string) (moderationdetail.Record, error) { return r, nil }), CurrentAccess{})
	owner := moderationdetail.Actor{UserID: r.AuthorID, Role: rbac.RoleUser}
	staff := moderationdetail.Actor{UserID: detailForeign, Role: rbac.RoleModerator}
	check := func(actor moderationdetail.Actor, want error) {
		t.Helper()
		result, err := service.Get(context.Background(), actor, r.ReviewID, r.DecisionID)
		if !errors.Is(err, want) || (want == nil && result.Reason == nil) || (want != nil && (result.Reason != nil || result.Comment != nil)) {
			t.Fatal("unexpected decision disclosure", err)
		}
	}
	check(owner, nil)
	check(staff, nil)
	check(moderationdetail.Actor{UserID: staff.UserID, Role: rbac.RoleUser}, moderationdetail.ErrNotFound)
	r.Hidden = true
	check(owner, moderationdetail.ErrNotFound)
	check(staff, moderationdetail.ErrNotFound)
	r.Hidden = false
	r.Track = "beyond-leetcode"
	check(owner, moderationdetail.ErrForbidden)
	owner.PremiumUntil = time.Now().Add(-time.Hour)
	check(owner, moderationdetail.ErrForbidden)
	owner.PremiumUntil = time.Now().Add(time.Hour)
	check(owner, nil)
	check(staff, nil)
	check(moderationdetail.Actor{UserID: staff.UserID, Role: rbac.RoleUser, PremiumUntil: owner.PremiumUntil}, moderationdetail.ErrNotFound)
	r.Hidden = true
	check(owner, moderationdetail.ErrNotFound)
	check(staff, moderationdetail.ErrNotFound)
	r.Hidden = false
	r.Track = "dsa"
	r.AuthorID = staff.UserID
	check(owner, moderationdetail.ErrNotFound)
}
