package entity

import (
	"testing"
	"time"
)

func TestPremiumBoundaries(t *testing.T) {
	end := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		delta             time.Duration
		reminded, expired bool
		want              string
	}{
		{-72*time.Hour - time.Nanosecond, false, false, ""},
		{-72 * time.Hour, false, false, "expiring"},
		{-time.Nanosecond, true, false, ""},
		{-time.Nanosecond, false, false, "expiring"},
		{0, false, false, "expired"},
		{0, true, false, "expired"},
		{time.Hour, true, true, ""},
	} {
		if got := DuePremiumNotice(end, end.Add(c.delta), c.reminded, c.expired); got != c.want {
			t.Fatalf("%v got %q", c, got)
		}
	}
	a := MembershipAudit{PreviousPremiumUntil: &end, CreatedAt: end}
	if a.Change() != "granted" {
		t.Fatal("boundary")
	}
	a.CreatedAt = end.Add(-time.Second)
	if a.Change() != "extended" {
		t.Fatal("renewal")
	}
	a.Action = MembershipRevoke
	if a.Change() != "revoked" {
		t.Fatal("revoke")
	}
}
