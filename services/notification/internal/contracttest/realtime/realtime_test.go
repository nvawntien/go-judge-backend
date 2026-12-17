package realtime_test

import (
	"context"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/testkit"
	"strings"
	"testing"
	"time"
)

func TestFoundationRealtimeProbe(t *testing.T) {
	now := time.Unix(200, 0)
	clock := testkit.NewClock(now)
	a := testkit.Actor()
	r := new(testkit.Revocations)
	tickets, err := auth.NewTickets([]byte(strings.Repeat("synthetic-key-", 4)), "astracode/notification-service", "notification-test")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := tickets.Issue(context.Background(), a, now, r)
	if err != nil {
		t.Fatal(err)
	}
	got, err := tickets.Parse(context.Background(), raw, now, r)
	if err != nil || got != a {
		t.Fatal("bound ticket", err)
	}
	// Ticket issuance never renews the original session; old token role remains until actual Auth revocation.
	r.Set(150, false)
	if _, err = tickets.Parse(context.Background(), raw, now, r); err == nil {
		t.Fatal("renewed authority")
	}
	r.Set(0, false)
	clock.Advance(6 * time.Minute)
	if auth.CheckOutput(context.Background(), a, now, clock.Now(), r) == nil {
		t.Fatal("unbounded output after pause")
	}
}
