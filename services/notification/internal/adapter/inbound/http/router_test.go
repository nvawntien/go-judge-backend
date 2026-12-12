package http_test

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go-judge-system/pkg/metrics"
	notificationhttp "go-judge-system/services/notification/internal/adapter/inbound/http"
	"go-judge-system/services/notification/internal/adapter/inbound/http/handler/inbox"
	"go-judge-system/services/notification/internal/adapter/inbound/http/handler/realtime"
	"go-judge-system/services/notification/internal/adapter/inbound/http/trust"
	"go-judge-system/services/notification/internal/adapter/outbound/stream"
	inboxapp "go-judge-system/services/notification/internal/application/usecase/inbox"
	realtimeapp "go-judge-system/services/notification/internal/application/usecase/realtime"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"go.yaml.in/yaml/v3"
)

const gateway = "spiffe://astracode/gateway"
const origin = "https://fixture.astracode.test"

type emptyStore struct{}

func (emptyStore) Snapshot(context.Context, auth.Actor) (entity.Snapshot, error) {
	return entity.Snapshot{Version: 9007199254740993}, nil
}
func (s emptyStore) ListOwned(ctx context.Context, actor auth.Actor, _, _ int) (entity.Snapshot, error) {
	return s.Snapshot(ctx, actor)
}
func (s emptyStore) CountUnread(ctx context.Context, actor auth.Actor) (entity.Snapshot, error) {
	return s.Snapshot(ctx, actor)
}
func (emptyStore) MarkReadOwned(context.Context, auth.Actor, uuid.UUID) (entity.ReadState, error) {
	return entity.ReadState{}, domain.ErrNotFound
}
func (emptyStore) Versions(context.Context, []uuid.UUID) (map[uuid.UUID]int64, error) {
	return nil, nil
}

func fixture(t *testing.T, resolve inbox.VerifierResolver, logger *zap.Logger, registry *metrics.Registry) (*gin.Engine, *stream.Hub) {
	t.Helper()
	clock, revocations := testkit.NewClock(time.Unix(200, 0)), new(testkit.Revocations)
	tickets, err := auth.NewTickets([]byte("synthetic-router-regression-key-only"), "astracode/notification-service", "fixture")
	if err != nil {
		t.Fatal(err)
	}
	limits := stream.DefaultLimits()
	limits.Connections, limits.PerOwner = 1, 1
	hub, err := stream.NewHub(emptyStore{}, clock, revocations, limits)
	if err != nil {
		t.Fatal(err)
	}
	if resolve == nil {
		resolve = func(r *http.Request) trust.IngressVerifier {
			return trust.GatewayHeaders{Request: r, GatewayURI: gateway, Now: clock.Now, Revocations: revocations}
		}
	}
	service := inboxapp.NewService(emptyStore{}, revocations, clock)
	ticketService := realtimeapp.NewTicketService(tickets, clock, revocations)
	router := notificationhttp.NewRouter(inbox.NewListNotificationsHandler(service, resolve),
		inbox.NewGetUnreadCountHandler(service, resolve), inbox.NewMarkReadHandler(service, resolve),
		realtime.NewTicketHandler(ticketService, resolve), realtime.NewStreamHandler(ticketService,
			realtimeapp.NewSnapshotService(emptyStore{}, clock, revocations), hub, clock, revocations, origin), logger, registry)
	return router, hub
}

func TestBusinessRouterMatchesReviewedOpenAPI(t *testing.T) {
	router, _ := fixture(t, nil, zap.NewNop(), nil)
	raw, err := os.ReadFile("../../../../../../openspec/changes/integrate-notifications-core/contracts/notification.openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var contract struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(raw, &contract); err != nil {
		t.Fatal(err)
	}
	actual := make(map[string]bool)
	for _, route := range router.Routes() {
		actual[route.Method+" "+strings.ReplaceAll(route.Path, ":notification_id", "{notification_id}")] = true
	}
	operations := 0
	for path, methods := range contract.Paths {
		for method := range methods {
			if method != "get" && method != "post" && method != "patch" {
				continue
			}
			operations++
			if !actual[strings.ToUpper(method)+" "+path] {
				t.Errorf("missing reviewed operation %s %s", method, path)
			}
		}
	}
	if operations != 5 || len(actual) != operations {
		t.Fatal("business router contains an unreviewed or missing operation")
	}
}

func TestBusinessRouterSharedRecoveryAndSecretSafeMetadata(t *testing.T) {
	core, records := observer.New(zap.DebugLevel)
	router, _ := fixture(t, func(*http.Request) trust.IngressVerifier {
		panic("synthetic-private-panic-do-not-log")
	}, zap.New(core), nil)
	r := httptest.NewRequest(http.MethodPost, "/api/v1/notifications/events/ticket", nil)
	r.Header.Set("Authorization", "Bearer synthetic-secret-do-not-log")
	r.Header.Set("Cookie", "synthetic-private-cookie")
	correlation := uuid.NewString()
	r.Header.Set("X-Request-ID", correlation)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != 500 || strings.Contains(w.Body.String(), "synthetic-private") {
		t.Fatal("panic did not receive the shared sanitized HTTP500 response")
	}
	entries := records.All()
	if len(entries) != 1 || entries[0].ContextMap()["correlation_id"] != correlation ||
		entries[0].ContextMap()["http_route"] != "/api/v1/notifications/events/ticket" ||
		entries[0].ContextMap()["outcome"] != "panic" {
		t.Fatal("shared recovery/request metadata/logger did not observe the actual router")
	}
	logged, _ := json.Marshal(entries)
	if strings.Contains(string(logged), "synthetic-private") || strings.Contains(string(logged), "synthetic-secret") {
		t.Fatal("request credentials or panic value reached logs")
	}
}

func TestBusinessRouterPreservesUnsupportedMethods(t *testing.T) {
	router, _ := fixture(t, nil, zap.NewNop(), nil)
	for _, tc := range []struct{ method, path, allow string }{
		{http.MethodGet, "/api/v1/notifications/events/ticket", http.MethodPost},
		{http.MethodHead, "/events/notifications", http.MethodGet},
		{http.MethodPost, "/events/notifications", http.MethodGet},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != 405 || w.Header().Get("Allow") != tc.allow {
			t.Errorf("method parity failed for %s %s", tc.method, tc.path)
		}
		if tc.path == "/events/notifications" && w.Body.Len() != 0 {
			t.Error("unsupported stream method emitted a body")
		}
	}
}

func TestGinRouterDoesNotAppendJSONAfterStreamPanic(t *testing.T) {
	const frame = "retry: 3000\n\n"
	router := notificationhttp.NewRouter(inbox.NewListNotificationsHandler(nil, nil),
		inbox.NewGetUnreadCountHandler(nil, nil), inbox.NewMarkReadHandler(nil, nil),
		realtime.NewTicketHandler(nil, nil), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = w.Write([]byte(frame))
			panic("synthetic-private-stream-panic")
		}), zap.NewNop(), nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/events/notifications?ticket=synthetic-secret", nil))
	if w.Code != 200 || w.Body.String() != frame {
		t.Fatal("Gin lost committed response accounting or appended a JSON panic body to SSE")
	}
}

func TestBusinessRouterPreservesTrailingSlashResponses(t *testing.T) {
	router, _ := fixture(t, nil, zap.NewNop(), nil)
	for _, tc := range []struct {
		method, path, location string
		status                 int
	}{
		{http.MethodGet, "/events/notifications/", "", 404},
		{http.MethodPost, "/api/v1/notifications/events/ticket/", "", 404},
		{http.MethodGet, "/api/v1/notifications/", "/api/v1/notifications?probe=1", 301},
		{http.MethodGet, "/api/v1/notifications/unread-count/", "/api/v1/notifications/unread-count?probe=1", 301},
		{http.MethodPatch, "/api/v1/notifications/00000000-0000-0000-0000-000000000001/read/",
			"/api/v1/notifications/00000000-0000-0000-0000-000000000001/read?probe=1", 307},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path+"?probe=1", nil))
		if w.Code != tc.status || w.Header().Get("Location") != tc.location {
			t.Errorf("trailing slash routing changed for %s %s: status %d", tc.method, tc.path, w.Code)
		}
	}
}

func TestBusinessRouterRejectsEncodedRealtimeSeparators(t *testing.T) {
	router, _ := fixture(t, nil, zap.NewNop(), nil)
	for _, tc := range []struct{ method, path string }{
		{http.MethodPost, "/api/v1/notifications/events%2Fticket"},
		{http.MethodGet, "/events%2fnotifications"},
		{http.MethodHead, "/events%2Fnotifications"},
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		if w.Code != http.StatusNotFound || w.Header().Get("Allow") != "" {
			t.Errorf("encoded route separator for %s returned %d, want 404", tc.method, w.Code)
		}
	}
}

func TestActualGinHTTPTransportTicketStreamReconnectAndCleanup(t *testing.T) {
	core, logs := observer.New(zap.DebugLevel)
	registry := metrics.New("notification-service")
	router, hub := fixture(t, nil, zap.New(core), registry)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if w.Code != http.StatusNotFound {
		t.Fatal("business router exposed the private metrics")
	}
	closed := make(chan struct{}, 2)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/events/notifications" {
			defer func() { closed <- struct{}{} }()
		}
		router.ServeHTTP(w, r)
	}))
	certificates, roots := clientCertificates(t, gateway, "spiffe://astracode/wrong-workload")
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS12, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots}
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)
	client := func(certificate *tls.Certificate) *http.Client {
		c := server.Client()
		transport := c.Transport.(*http.Transport).Clone()
		transport.TLSClientConfig = transport.TLSClientConfig.Clone()
		if certificate != nil {
			transport.TLSClientConfig.Certificates = []tls.Certificate{*certificate}
		}
		c = &http.Client{Transport: transport, Timeout: 3 * time.Second}
		t.Cleanup(transport.CloseIdleConnections)
		return c
	}
	good, wrong, missing := client(&certificates[0]), client(&certificates[1]), client(nil)
	request := func(method, path string) *http.Request {
		r, err := http.NewRequestWithContext(t.Context(), method, server.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("X-User-ID", testkit.Actor().UserID.String())
		r.Header.Set("X-Role", "user")
		r.Header.Set("X-Token-Iat", "100")
		r.Header.Set("X-Token-Exp", "1000")
		return r
	}
	if response, err := missing.Do(request(http.MethodGet, "/api/v1/notifications")); err == nil {
		response.Body.Close()
		t.Fatal("private transport accepted a client without a verified certificate")
	}
	denied, err := wrong.Do(request(http.MethodPost, "/api/v1/notifications/events/ticket"))
	if err != nil {
		t.Fatal("verified wrong-workload TLS exchange failed before authorization")
	}
	denied.Body.Close()
	if denied.StatusCode != 401 {
		t.Fatal("valid certificate with wrong workload URI obtained a ticket")
	}
	for _, path := range []string{"/api/v1/notifications", "/api/v1/notifications/unread-count"} {
		response, err := good.Do(request(http.MethodGet, path))
		if err != nil {
			t.Fatal("verified gateway could not read Inbox snapshot")
		}
		var envelope struct {
			Code int `json:"code"`
			Data struct {
				Version string `json:"version"`
			} `json:"data"`
		}
		err = json.NewDecoder(response.Body).Decode(&envelope)
		response.Body.Close()
		if err != nil || response.StatusCode != 200 || envelope.Code != 20000 ||
			envelope.Data.Version != "9007199254740993" || response.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("actual Gin Inbox/count changed authorization, exact revision or REST envelope")
		}
	}
	for range 2 {
		issued, err := good.Do(request(http.MethodPost, "/api/v1/notifications/events/ticket"))
		if err != nil {
			t.Fatal("ticket HTTP exchange failed")
		}
		var envelope struct {
			Code int `json:"code"`
			Data struct {
				Ticket string `json:"ticket"`
			} `json:"data"`
		}
		err = json.NewDecoder(issued.Body).Decode(&envelope)
		issued.Body.Close()
		if err != nil || issued.StatusCode != 200 || envelope.Code != 20000 || envelope.Data.Ticket == "" {
			t.Fatal("named Gin ticket handler changed the REST response")
		}
		r := request(http.MethodGet, "/events/notifications?ticket="+url.QueryEscape(envelope.Data.Ticket))
		r.Header.Set("Origin", origin)
		response, err := good.Do(r)
		if err != nil {
			t.Fatal("actual HTTP stream did not flush its admission response")
		}
		reader := bufio.NewReader(response.Body)
		var frames strings.Builder
		for blanks := 0; blanks < 2; {
			line, err := reader.ReadString('\n')
			if err != nil {
				t.Fatal("actual HTTP stream did not flush retry and snapshot frames")
			}
			frames.WriteString(line)
			if line == "\n" {
				blanks++
			}
		}
		activeMetrics := scrapeMetrics(t, registry, "1")
		response.Body.Close()
		if response.StatusCode != 200 || response.Header.Get("Content-Type") != "text/event-stream" ||
			response.Header.Get("Access-Control-Allow-Origin") != origin ||
			!strings.Contains(frames.String(), "retry: 3000\n\n") ||
			!strings.Contains(frames.String(), "event: notification.snapshot\nid: 9007199254740993\n") {
			t.Fatal("Gin bridge changed stream headers, framing or exact revision")
		}
		select {
		case <-closed:
		case <-time.After(2 * time.Second):
			t.Fatal("disconnect did not release the actual HTTP handler")
		}
		slot, err := hub.Subscribe(t.Context(), testkit.Actor(), 0)
		if err != nil {
			t.Fatal("Gin transport leaked reserved stream capacity")
		}
		slot.Close()
		logged, _ := json.Marshal(logs.All())
		closedMetrics := scrapeMetrics(t, registry, "0")
		if !strings.Contains(closedMetrics, `astra_sse_connection_duration_seconds_count{outcome="cancelled",`) ||
			!strings.Contains(closedMetrics, `route="/events/notifications"`) {
			t.Fatal("stream closure outcome or registered route missing from metrics")
		}
		for _, telemetry := range []string{string(logged), activeMetrics, closedMetrics} {
			if strings.Contains(telemetry, envelope.Data.Ticket) || strings.Contains(telemetry, testkit.Actor().UserID.String()) {
				t.Fatal("stream ticket or actor identity entered telemetry")
			}
		}
	}
}

func scrapeMetrics(t *testing.T, registry *metrics.Registry, activeStreams string) string {
	t.Helper()
	w := httptest.NewRecorder()
	registry.Handler().ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	body := w.Body.String()
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "astra_sse_connections{") && strings.HasSuffix(line, "} "+activeStreams) {
			return body
		}
	}
	t.Fatalf("scrape returned status %d without the expected active stream count %s", w.Code, activeStreams)
	return ""
}

func clientCertificates(t *testing.T, identities ...string) ([]tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	ca, err = x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	certificates := make([]tls.Certificate, 0, len(identities))
	for i, identity := range identities {
		uri, err := url.Parse(identity)
		if err != nil {
			t.Fatal(err)
		}
		leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		leaf := &x509.Certificate{SerialNumber: big.NewInt(int64(i + 2)), URIs: []*url.URL{uri},
			KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
			NotBefore: ca.NotBefore, NotAfter: ca.NotAfter}
		der, err := x509.CreateCertificate(rand.Reader, leaf, ca, &leafKey.PublicKey, key)
		if err != nil {
			t.Fatal(err)
		}
		certificates = append(certificates, tls.Certificate{Certificate: [][]byte{der, ca.Raw}, PrivateKey: leafKey})
	}
	return certificates, roots
}
