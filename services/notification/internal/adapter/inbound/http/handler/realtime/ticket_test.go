package realtime_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/services/notification/internal/adapter/inbound/http/handler/realtime"
	"go-judge-system/services/notification/internal/adapter/inbound/http/trust"
	usecase "go-judge-system/services/notification/internal/application/usecase/realtime"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/testkit"
)

const (
	ticketPath = "/api/v1/notifications/events/ticket"
	gatewayURI = "spiffe://astracode.test/gateway"
)

func setup(t *testing.T) (*usecase.TicketService, *testkit.Clock, *testkit.Revocations) {
	t.Helper()
	tickets, err := auth.NewTickets([]byte("synthetic-notification-key-for-tests-only"), "astracode/notification-service", "notification-test")
	if err != nil {
		t.Fatal(err)
	}
	clock := testkit.NewClock(time.Unix(200, 0))
	revocations := new(testkit.Revocations)
	return usecase.NewTicketService(tickets, clock, revocations), clock, revocations
}

func gatewayRequest(t *testing.T, path string, body io.Reader) *http.Request {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, path, body)
	uri, err := url.Parse(gatewayURI)
	if err != nil {
		t.Fatal(err)
	}
	r.TLS = &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{{URIs: []*url.URL{uri}}}}}
	r.Header.Set("X-User-ID", testkit.Actor().UserID.String())
	r.Header.Set("X-Role", string(auth.User))
	r.Header.Set("X-Token-Iat", "100")
	r.Header.Set("X-Token-Exp", "220")
	return r
}

func handler(service *usecase.TicketService, clock *testkit.Clock, revocations *testkit.Revocations) http.Handler {
	h := realtime.NewTicketHandler(service, func(request *http.Request) trust.IngressVerifier {
		return trust.GatewayHeaders{
			Request: request, GatewayURI: gatewayURI, Now: clock.Now, Revocations: revocations,
		}
	})
	return ticketRouter(h)
}

func ticketRouter(h *realtime.TicketHandler) http.Handler {
	router := gin.New()
	router.POST(ticketPath, h.Handle)
	return router
}

func requestJSON(t *testing.T, h http.Handler, r *http.Request, status int) map[string]json.RawMessage {
	t.Helper()
	response := httptest.NewRecorder()
	h.ServeHTTP(response, r)
	if response.Code != status {
		t.Fatalf("HTTP status = %d, want %d", response.Code, status)
	}
	if response.Header().Get("Cache-Control") != "no-store" || response.Header().Get("Content-Type") != "application/json" {
		t.Fatal("ticket response must be non-cacheable JSON")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(response.Body.Bytes(), &fields); err != nil {
		t.Fatal("invalid response JSON")
	}
	return fields
}

func TestIssueTicketHTTPResponseMatchesRESTR1(t *testing.T) {
	service, clock, revocations := setup(t)
	fields := requestJSON(t, handler(service, clock, revocations), gatewayRequest(t, ticketPath, nil), http.StatusOK)
	if len(fields) != 4 || string(fields["status"]) != `"success"` || string(fields["code"]) != "20000" || string(fields["msg"]) != `""` {
		t.Fatal("unexpected r1 success envelope")
	}
	var data map[string]string
	if err := json.Unmarshal(fields["data"], &data); err != nil || len(data) != 2 || data["ticket"] == "" || data["expires_at"] != "1970-01-01T00:03:40Z" {
		t.Fatal("response did not contain only a ticket and the bound UTC expiry")
	}
	actor, err := service.Verify(t.Context(), data["ticket"])
	expected := testkit.Actor()
	expected.SessionEXP = 220
	if err != nil || actor != expected {
		t.Fatalf("handler did not issue a ticket for the verified gateway actor: %v", err)
	}
}

func TestIssueTicketHTTPRejectsCallerOverridesAndUnsafeSessions(t *testing.T) {
	for _, tc := range []struct {
		name    string
		setup   func(*http.Request, *testkit.Revocations)
		status  int
		code    string
		message string
	}{
		{"user_id query", func(r *http.Request, _ *testkit.Revocations) { r.URL.RawQuery = "user_id=other" }, 400, "40000", "invalid request"},
		{"owner in body", func(r *http.Request, _ *testkit.Revocations) {
			body := `{"user_id":"other"}`
			r.Body, r.ContentLength = io.NopCloser(strings.NewReader(body)), int64(len(body))
		}, 400, "40000", "invalid request"},
		{"unknown length body", func(r *http.Request, _ *testkit.Revocations) {
			r.Body, r.ContentLength = io.NopCloser(strings.NewReader("{}")), -1
		}, 400, "40000", "invalid request"},
		{"forged direct ingress headers", func(r *http.Request, _ *testkit.Revocations) { r.TLS = nil }, 401, "40100", "authentication required"},
		{"missing identity", func(r *http.Request, _ *testkit.Revocations) { r.Header.Del("X-User-ID") }, 401, "40100", "authentication required"},
		{"missing original exp", func(r *http.Request, _ *testkit.Revocations) { r.Header.Del("X-Token-Exp") }, 401, "40100", "authentication required"},
		{"forged exp", func(r *http.Request, _ *testkit.Revocations) { r.Header.Add("X-Token-Exp", "900") }, 401, "40100", "authentication required"},
		{"wrong gateway", func(r *http.Request, _ *testkit.Revocations) {
			r.TLS.VerifiedChains[0][0].URIs = []*url.URL{{Scheme: "spiffe", Host: "other.test"}}
		}, 401, "40100", "authentication required"},
		{"unsupported role", func(r *http.Request, _ *testkit.Revocations) { r.Header.Set("X-Role", "contributor") }, 403, "40300", "forbidden"},
		{"logout cutoff", func(_ *http.Request, revocations *testkit.Revocations) { revocations.Set(150, false) }, 401, "40100", "authentication required"},
		{"revocation unavailable", func(_ *http.Request, revocations *testkit.Revocations) { revocations.Set(0, true) }, 503, "50300", "temporarily unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			service, clock, revocations := setup(t)
			r := gatewayRequest(t, ticketPath, nil)
			tc.setup(r, revocations)
			fields := requestJSON(t, handler(service, clock, revocations), r, tc.status)
			message, _ := json.Marshal(tc.message)
			if len(fields) != 3 || string(fields["status"]) != `"error"` || string(fields["code"]) != tc.code || string(fields["msg"]) != string(message) {
				t.Fatal("r1 error envelope must omit ticket data and internal details")
			}
		})
	}
}

type brokenIngress struct{}

func (brokenIngress) Verify(context.Context) (trust.VerifiedIdentity, error) {
	return trust.VerifiedIdentity{}, errors.New("private diagnostic with synthetic-credential text")
}

func TestIssueTicketHTTPSanitizesUnexpectedErrors(t *testing.T) {
	service, _, _ := setup(t)
	h := realtime.NewTicketHandler(service, func(*http.Request) trust.IngressVerifier { return brokenIngress{} })
	fields := requestJSON(t, ticketRouter(h), gatewayRequest(t, ticketPath, nil), http.StatusInternalServerError)
	if len(fields) != 3 || string(fields["status"]) != `"error"` || string(fields["code"]) != "50000" || string(fields["msg"]) != `"internal error"` {
		t.Fatal("unexpected errors must return only the safe r1 envelope")
	}
}
