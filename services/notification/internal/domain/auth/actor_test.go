package auth_test

import (
	"context"
	"github.com/golang-jwt/jwt/v5"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/testkit"
	"strings"
	"testing"
	"time"
)

func TestSharedActorPolicy(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(200, 0)
	a := testkit.Actor()
	r := new(testkit.Revocations)
	if a.Check(ctx, now, r) != nil {
		t.Fatal("valid actor")
	}
	for _, change := range []func(*auth.Actor){func(a *auth.Actor) { a.TrustedIngress = false }, func(a *auth.Actor) { a.SessionEXP = 200 }, func(a *auth.Actor) { a.SessionIAT = 300 }, func(a *auth.Actor) { a.Role = "contributor" }, func(a *auth.Actor) { a.SessionEXP = 0 }} {
		bad := a
		change(&bad)
		if bad.Check(ctx, now, r) == nil {
			t.Fatal("invalid actor accepted")
		}
	}
	if a.Check(ctx, now, nil) == nil {
		t.Fatal("unavailable revocations")
	}
	r.Set(100, false)
	if a.Check(ctx, now, r) == nil {
		t.Fatal("exclusive logout cutoff")
	}
	// Existing role semantics: no fabricated database re-read; a valid staff token remains staff until revoked.
	r.Set(0, false)
	a.Role = auth.Moderator
	if a.Check(ctx, now, r) != nil || !a.Visible(a.UserID, "moderator_digest") {
		t.Fatal("redesigned role refresh")
	}
}
func TestTicketClaimsAndTransitions(t *testing.T) {
	key := []byte(strings.Repeat("synthetic-key", 4))
	tickets, e := auth.NewTickets(key, "astracode/notification-service", "notification")
	if e != nil {
		t.Fatal(e)
	}
	ctx := context.Background()
	a := testkit.Actor()
	a.SessionEXP = 230
	now := time.Unix(200, 0)
	r := new(testkit.Revocations)
	raw, e := tickets.Issue(ctx, a, now, r)
	if e != nil {
		t.Fatal(e)
	}
	got, e := tickets.Parse(ctx, raw, now, r)
	if e != nil || got != a {
		t.Fatal("valid ticket", e)
	}
	if _, e = tickets.Parse(ctx, raw, time.Unix(230, 0), r); e == nil {
		t.Fatal("expiration extended session")
	}
	valid := auth.TicketClaims{Issuer: "astracode/notification-service", Subject: a.UserID.String(), Audience: "notification-stream", Purpose: "notification_stream", Role: a.Role, SessionIAT: a.SessionIAT, SessionEXP: 230, IssuedAt: 200, ExpiresAt: 230}
	for _, change := range []func(*auth.TicketClaims){func(c *auth.TicketClaims) { c.Purpose = "submission_stream" }, func(c *auth.TicketClaims) { c.ExpiresAt = 231 }, func(c *auth.TicketClaims) { c.SessionIAT = 201 }, func(c *auth.TicketClaims) { c.Subject = "bad" }, func(c *auth.TicketClaims) { c.Audience = "submission-stream" }} {
		c := valid
		change(&c)
		tok := jwt.NewWithClaims(jwt.SigningMethodHS256, c)
		tok.Header["kid"] = "notification"
		s, _ := tok.SignedString(key)
		if _, e = tickets.Parse(ctx, s, now, r); e == nil {
			t.Fatal("bad claims accepted")
		}
	}
	r.Set(150, false)
	if _, e = tickets.Parse(ctx, raw, now, r); e == nil {
		t.Fatal("ticket renewed revoked session")
	}
	r.Set(0, true)
	if _, e = tickets.Parse(ctx, raw, now, r); e == nil {
		t.Fatal("outage accepted")
	}
}
