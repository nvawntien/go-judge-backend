// These deterministic checks compose only accepted Foundation boundaries.
// They are not feature, SQL, Kafka, browser, physical deadline, or managed acceptance.
package integration_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/adapter/inbound/http/trust"
	"go-judge-system/services/notification/internal/adapter/inbound/kafka/base"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/container"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

var (
	_ outbound.Clock                    = (*testkit.Clock)(nil)
	_ outbound.Revocations              = (*testkit.Revocations)(nil)
	_ outbound.EffectUnitOfWork         = (*testkit.MemoryTransactions)(nil)
	_ outbound.ReviewCountsReader       = (*testkit.RPC)(nil)
	_ outbound.DigestRecipientDirectory = (*testkit.RPC)(nil)
	_ outbound.EmailRecipientResolver   = (*testkit.RPC)(nil)
	_ outbound.ReminderAuthority        = (*testkit.RPC)(nil)
)

func TestDisabledCompositionNeedsOnlyOwningSchemaAndExposesOnlyHealth(t *testing.T) {
	// No external client, worker, consumer, SMTP adapter or feature store is
	// constructed. ServeHTTP does not bind a socket or start the server.
	checks := 0
	app, err := container.New(context.Background(), container.DefaultConfig(), func(context.Context) error {
		checks++
		return nil
	})
	if err != nil || checks != 1 {
		t.Fatalf("owning gate: app=%v checks=%d err=%v", app, checks, err)
	}
	t.Cleanup(func() {
		if err := app.Close(context.Background()); err != nil {
			t.Error(err)
		}
	})
	if app.Server.Addr != "127.0.0.1:8084" || app.Config.ShutdownTimeout != 5*time.Second {
		t.Fatal("disabled listener/shutdown boundary changed")
	}
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/api/v1/notifications"},
		{http.MethodGet, "/api/v1/notifications/unread-count"},
		{http.MethodPatch, "/api/v1/notifications/11111111-1111-4111-8111-111111111111/read"},
		{http.MethodPost, "/api/v1/notifications/events/ticket"},
		{http.MethodGet, "/events/notifications?ticket=synthetic"},
		{http.MethodPost, "/internal/reminders"},
		{http.MethodPost, "/auth.v1.ModeratorDirectoryService/ListDigestRecipients"},
		{http.MethodPost, "/problem.v1.ReviewDigestService/GetWaitingReviewCounts"},
	} {
		t.Run(route.method+route.path, func(t *testing.T) {
			response := httptest.NewRecorder()
			app.Server.Handler.ServeHTTP(response, httptest.NewRequest(route.method, route.path, nil))
			if response.Code != http.StatusNotFound {
				t.Fatalf("business route became available: %d", response.Code)
			}
		})
	}
	response := httptest.NewRecorder()
	app.Server.Handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if response.Code != http.StatusOK || response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("health contract")
	}
	if checks != 1 {
		t.Fatal("request processing reexecuted owning schema gate")
	}
}

func TestDisabledCompositionRejectsEveryFeatureBeforeSchemaAccess(t *testing.T) {
	for name, enable := range map[string]func(*container.Config){
		"inbox":      func(c *container.Config) { c.Inbox = true },
		"moderation": func(c *container.Config) { c.Moderation = true },
		"digest":     func(c *container.Config) { c.Digest = true },
		"realtime":   func(c *container.Config) { c.Realtime = true },
		"email":      func(c *container.Config) { c.Email = true },
		"reminders":  func(c *container.Config) { c.Reminders = true },
	} {
		t.Run(name, func(t *testing.T) {
			cfg := container.DefaultConfig()
			enable(&cfg)
			app, err := container.New(context.Background(), cfg, func(context.Context) error {
				t.Fatal("disabled feature validation touched schema")
				return nil
			})
			if app != nil || err == nil {
				t.Fatal("unreviewed feature composition admitted")
			}
		})
	}
}

func TestOwningSchemaUnavailableOrCancelledCannotProduceHealthApp(t *testing.T) {
	if app, err := container.New(context.Background(), container.DefaultConfig(), nil); app != nil || err == nil {
		t.Fatal("absent owning gate produced app")
	}
	if app, err := container.New(context.Background(), container.DefaultConfig(), func(context.Context) error {
		return domain.ErrUnavailable
	}); app != nil || !errors.Is(err, domain.ErrUnavailable) {
		t.Fatal("schema unavailability converted to health success")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if app, err := container.New(ctx, container.DefaultConfig(), func(gateContext context.Context) error {
		return gateContext.Err()
	}); app != nil || !errors.Is(err, context.Canceled) {
		t.Fatal("owning gate lost cancellation")
	}
}

func gateway(role auth.Role, now time.Time, revocations auth.Revocations) trust.GatewayHeaders {
	uri, _ := url.Parse("spiffe://synthetic.invalid/gateway")
	request := httptest.NewRequest(http.MethodGet, "https://synthetic.invalid/api/v1/notifications", nil)
	request.Header.Set("X-User-ID", testkit.Actor().UserID.String())
	request.Header.Set("X-Role", string(role))
	request.Header.Set("X-Token-Iat", "100")
	request.Header.Set("X-Token-Exp", "1000")
	// This is a verifier-boundary double, not evidence of a TLS handshake.
	request.TLS = &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{{URIs: []*url.URL{uri}}}}}
	return trust.GatewayHeaders{Request: request, GatewayURI: uri.String(), Now: func() time.Time { return now }, Revocations: revocations}
}

func TestTrustedActorTicketAndVisibilityUseOnePolicy(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(200, 0)
	tickets, err := auth.NewTickets([]byte(strings.Repeat("synthetic-key-", 4)), "astracode/notification-service", "integration-test")
	if err != nil {
		t.Fatal(err)
	}
	for _, role := range []auth.Role{auth.User, auth.Moderator, auth.Admin} {
		t.Run(string(role), func(t *testing.T) {
			revocations := new(testkit.Revocations)
			g := gateway(role, now, revocations)
			actor, err := trust.Actor(ctx, g)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := tickets.Issue(ctx, actor, now, revocations)
			if err != nil {
				t.Fatal(err)
			}
			streamActor, err := tickets.Parse(ctx, raw, now, revocations)
			if err != nil || streamActor != actor {
				t.Fatal("ticket changed REST actor authority", err)
			}
			for _, kind := range []entity.Kind{entity.PrecheckFailed, entity.ModeratorDigest, entity.ContestStartingSoon} {
				want := kind != entity.ModeratorDigest || role == auth.Moderator || role == auth.Admin
				if actor.Visible(actor.UserID, string(kind)) != want || streamActor.Visible(actor.UserID, string(kind)) != want {
					t.Fatalf("REST/stream owned visibility mismatch for %s", kind)
				}
				other := uuid.MustParse("22222222-2222-4222-8222-222222222222")
				if actor.Visible(other, string(kind)) || streamActor.Visible(other, string(kind)) {
					t.Fatal("role granted another recipient's row")
				}
			}
			// No ticket issuance time can replace original session authority.
			revocations.Set(actor.SessionIAT, false)
			if actor.Check(ctx, now, revocations) == nil || auth.CheckOutput(ctx, streamActor, now, now, revocations) == nil {
				t.Fatal("revocation differed across REST and output")
			}
			if _, err := tickets.Parse(ctx, raw, now, revocations); err == nil {
				t.Fatal("revocation bypass through ticket recovery")
			}
			revocations.Set(0, true)
			if actor.Check(ctx, now, revocations) == nil || auth.CheckOutput(ctx, streamActor, now, now, revocations) == nil {
				t.Fatal("revocation outage became authorization")
			}
		})
	}
}

func TestUntrustedOrExpiredIngressCannotBootstrapStreamAuthority(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(200, 0)
	for name, corrupt := range map[string]func(*trust.GatewayHeaders){
		"direct":          func(g *trust.GatewayHeaders) { g.Request.TLS = nil },
		"unverified_peer": func(g *trust.GatewayHeaders) { g.Request.TLS.VerifiedChains = nil },
		"wrong_peer":      func(g *trust.GatewayHeaders) { g.GatewayURI += "/wrong" },
		"duplicate_exp":   func(g *trust.GatewayHeaders) { g.Request.Header.Add("X-Token-Exp", "9999") },
		"expired":         func(g *trust.GatewayHeaders) { g.Request.Header.Set("X-Token-Exp", "200") },
		"unknown_role":    func(g *trust.GatewayHeaders) { g.Request.Header.Set("X-Role", "owner") },
	} {
		t.Run(name, func(t *testing.T) {
			g := gateway(auth.User, now, new(testkit.Revocations))
			corrupt(&g)
			g.Request.Header.Set("X-Forwarded-Client-Cert", "synthetic-spoof")
			g.Request.RemoteAddr = "127.0.0.1:1234"
			if actor, err := trust.Actor(ctx, g); err == nil || actor != (auth.Actor{}) {
				t.Fatal("untrusted ingress produced bootstrap actor")
			}
		})
	}
}

func TestEffectFailureAndUnresolvedPredecessorPreservePartitionHold(t *testing.T) {
	ctx := context.Background()
	tx := testkit.NewTransactions()
	frontier := base.NewFrontier(1, 8)
	for _, offset := range []int64{10, 11} {
		if err := frontier.Observe(1, offset); err != nil {
			t.Fatal(err)
		}
	}
	fact := entity.Fact{Source: "synthetic", ID: uuid.MustParse("33333333-3333-4333-8333-333333333333"), Digest: [32]byte{1}}
	position := entity.Position{Topic: "synthetic", Partition: 0, Offset: 10}
	disposition := entity.Disposition{Position: position, Category: "completed", Digest: fact.Digest}
	effects := []entity.Effect{{RecipientID: testkit.Actor().UserID, TargetID: uuid.MustParse("44444444-4444-4444-8444-444444444444"), Channel: string(entity.InApp)}}
	tx.FailNext()
	if _, err := tx.ApplyFactOnce(ctx, fact, effects, disposition); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatal("expected failed owning transaction")
	}
	if a, b, c := tx.Counts(); a+b+c != 0 {
		t.Fatal("failed transaction leaked facts/effects/disposition")
	}
	if err := frontier.Durable(1, 11); err != nil {
		t.Fatal(err)
	}
	marks := []int64{}
	if err := frontier.Acknowledge(1, func(next int64) { marks = append(marks, next) }); err != nil || len(marks) != 0 {
		t.Fatal("unresolved predecessor advanced frontier", err)
	}
	if _, err := tx.ApplyFactOnce(ctx, fact, effects, disposition); err != nil {
		t.Fatal(err)
	}
	if err := frontier.Durable(1, 10); err != nil {
		t.Fatal(err)
	}
	if err := frontier.Acknowledge(1, func(next int64) { marks = append(marks, next) }); err != nil || len(marks) != 1 || marks[0] != 12 {
		t.Fatal("committed contiguous records did not advance together", err)
	}
	if got, err := tx.ApplyFactOnce(ctx, fact, effects, disposition); err != nil || !got.Existing {
		t.Fatal("identical replay lost fact/effect identity", err)
	}
	if a, b, c := tx.Counts(); a != 1 || b != 1 || c != 1 {
		t.Fatal("identical replay duplicated effect/disposition")
	}
}
