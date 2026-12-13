package realtime_test

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"go-judge-system/services/notification/internal/application/usecase/realtime"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/testkit"
)

const (
	issuer  = "astracode/notification-service"
	keyID   = "notification-test"
	testKey = "synthetic-notification-key-for-tests-only"
)

func newService(t *testing.T) (*realtime.TicketService, *testkit.Clock, *testkit.Revocations) {
	t.Helper()
	tickets, err := auth.NewTickets([]byte(testKey), issuer, keyID)
	if err != nil {
		t.Fatal(err)
	}
	clock := testkit.NewClock(time.Unix(200, 500_000_000))
	revocations := new(testkit.Revocations)
	return realtime.NewTicketService(tickets, clock, revocations), clock, revocations
}

func TestTicketIssuePreservesOriginalSessionAndExpiry(t *testing.T) {
	for _, tc := range []struct {
		name       string
		sessionExp int64
		ticketExp  int64
	}{
		{"minute ceiling", 1000, 260},
		{"original session ceiling", 220, 220},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, clock, _ := newService(t)
			actor := testkit.Actor()
			actor.Role, actor.SessionEXP = auth.Moderator, tc.sessionExp

			ticket, err := service.Issue(t.Context(), actor)
			if err != nil {
				t.Fatal(err)
			}
			if !ticket.ExpiresAt.Equal(time.Unix(tc.ticketExp, 0)) || ticket.ExpiresAt.Location() != time.UTC {
				t.Fatalf("unexpected UTC expiry: %v", ticket.ExpiresAt)
			}
			claims := new(auth.TicketClaims)
			if _, _, err := jwt.NewParser().ParseUnverified(ticket.Value, claims); err != nil {
				t.Fatal("could not read issued claims")
			}
			if claims.IssuedAt != 200 || claims.ExpiresAt != tc.ticketExp ||
				claims.SessionIAT != actor.SessionIAT || claims.SessionEXP != actor.SessionEXP {
				t.Fatal("ticket expiry or original session differs from contract")
			}

			clock.Advance(ticket.ExpiresAt.Sub(clock.Now()) - time.Nanosecond)
			got, err := service.Verify(t.Context(), ticket.Value)
			if err != nil || got != actor {
				t.Fatalf("ticket did not resolve to its original actor before expiry: %v", err)
			}
			clock.Advance(time.Nanosecond)
			if got, err := service.Verify(t.Context(), ticket.Value); got != (auth.Actor{}) || !errors.Is(err, domain.ErrUnauthenticated) {
				t.Fatal("ticket must be rejected at the exact admission expiry")
			}
		})
	}
}

func TestTicketIssueRejectsInvalidActor(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*auth.Actor)
		want   error
	}{
		{"untrusted", func(a *auth.Actor) { a.TrustedIngress = false }, domain.ErrUnauthenticated},
		{"missing expiry", func(a *auth.Actor) { a.SessionEXP = 0 }, domain.ErrUnauthenticated},
		{"expired session", func(a *auth.Actor) { a.SessionEXP = 200 }, domain.ErrUnauthenticated},
		{"missing owner", func(a *auth.Actor) { a.UserID = [16]byte{} }, domain.ErrUnauthenticated},
		{"unsupported role", func(a *auth.Actor) { a.Role = "contributor" }, domain.ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, _, _ := newService(t)
			actor := testkit.Actor()
			tc.change(&actor)
			if got, err := service.Issue(t.Context(), actor); got != (realtime.IssuedTicket{}) || !errors.Is(err, tc.want) {
				t.Fatalf("expected denial without a ticket, got %v", err)
			}
		})
	}
}

func TestTicketVerifyRejectsInvalidCredentials(t *testing.T) {
	service, _, _ := newService(t)
	actor := testkit.Actor()
	ticket, err := service.Issue(t.Context(), actor)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(ticket.Value, ".")
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal("could not decode synthetic ticket payload")
	}
	other := "22222222-2222-4222-8222-222222222222"
	tampered := strings.Join([]string{
		parts[0],
		base64.RawURLEncoding.EncodeToString([]byte(strings.Replace(string(payload), actor.UserID.String(), other, 1))),
		parts[2],
	}, ".")

	sign := func(change func(*auth.TicketClaims), method jwt.SigningMethod, kid, key string) string {
		t.Helper()
		claims := auth.TicketClaims{
			Issuer: issuer, Subject: actor.UserID.String(), Audience: "notification-stream",
			IssuedAt: 200, ExpiresAt: 260, Purpose: "notification_stream",
			Role: actor.Role, SessionIAT: actor.SessionIAT, SessionEXP: actor.SessionEXP,
		}
		if change != nil {
			change(&claims)
		}
		token := jwt.NewWithClaims(method, claims)
		token.Header["kid"] = kid
		value, err := token.SignedString([]byte(key))
		if err != nil {
			t.Fatal("could not sign synthetic fixture")
		}
		return value
	}

	for _, tc := range []struct{ name, value string }{
		{"missing", ""},
		{"malformed", "not-a-ticket"},
		{"tampered owner", tampered},
		{"invalid owner", sign(func(c *auth.TicketClaims) { c.Subject = "foreign" }, jwt.SigningMethodHS256, keyID, testKey)},
		{"wrong purpose", sign(func(c *auth.TicketClaims) { c.Purpose = "submission_stream" }, jwt.SigningMethodHS256, keyID, testKey)},
		{"wrong issuer", sign(func(c *auth.TicketClaims) { c.Issuer = "astracode/submission-service" }, jwt.SigningMethodHS256, keyID, testKey)},
		{"wrong audience", sign(func(c *auth.TicketClaims) { c.Audience = "submission-stream" }, jwt.SigningMethodHS256, keyID, testKey)},
		{"wrong key ID", sign(nil, jwt.SigningMethodHS256, "other-test-key-id", testKey)},
		{"wrong signing key", sign(nil, jwt.SigningMethodHS256, keyID, "synthetic-different-key-for-tests-only")},
		{"wrong algorithm", sign(nil, jwt.SigningMethodHS384, keyID, testKey)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, err := service.Verify(t.Context(), tc.value); got != (auth.Actor{}) || !errors.Is(err, domain.ErrUnauthenticated) {
				t.Fatalf("expected invalid ticket to yield no actor, got %v", err)
			}
		})
	}
}

func TestTicketRevocationFailsClosedForIssueAndVerify(t *testing.T) {
	for _, tc := range []struct {
		name    string
		cutoff  int64
		missing bool
		want    error
	}{
		{"cutoff at original iat", 100, false, domain.ErrUnauthenticated},
		{"cutoff after original iat and before ticket iat", 150, false, domain.ErrUnauthenticated},
		{"revocation unavailable", 0, true, domain.ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, _, revocations := newService(t)
			actor := testkit.Actor()
			ticket, err := service.Issue(t.Context(), actor)
			if err != nil {
				t.Fatal(err)
			}

			revocations.Set(tc.cutoff, tc.missing)
			if got, err := service.Issue(t.Context(), actor); got != (realtime.IssuedTicket{}) || !errors.Is(err, tc.want) {
				t.Fatalf("issue must fail closed: %v", err)
			}
			if got, err := service.Verify(t.Context(), ticket.Value); got != (auth.Actor{}) || !errors.Is(err, tc.want) {
				t.Fatalf("verify must fail closed: %v", err)
			}
		})
	}
}

func TestTicketTokenRoleAndOwnerRemainBound(t *testing.T) {
	service, clock, _ := newService(t)
	oldActor := testkit.Actor()
	oldActor.Role = auth.Moderator
	oldTicket, err := service.Issue(t.Context(), oldActor)
	if err != nil {
		t.Fatal(err)
	}
	clock.Advance(2 * time.Second)
	newActor := oldActor
	newActor.Role, newActor.SessionIAT, newActor.SessionEXP = auth.User, 202, 850
	newTicket, err := service.Issue(t.Context(), newActor)
	if err != nil {
		t.Fatal(err)
	}
	otherOwner := [16]byte{2}
	for _, tc := range []struct {
		value string
		actor auth.Actor
	}{
		{oldTicket.Value, oldActor},
		{newTicket.Value, newActor},
	} {
		got, err := service.Verify(t.Context(), tc.value)
		if err != nil || got != tc.actor {
			t.Fatalf("ticket lost its verified token role, owner or session: %v", err)
		}
		if got.Visible(otherOwner, "precheck_failed") ||
			got.Visible(tc.actor.UserID, "moderator_digest") != (tc.actor.Role == auth.Moderator) {
			t.Fatal("ticket must not grant a different owner's data or an upgraded role")
		}
	}
}
