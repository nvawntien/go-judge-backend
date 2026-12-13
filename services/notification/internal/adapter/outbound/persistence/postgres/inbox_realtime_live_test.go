package postgres

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	notificationhttp "go-judge-system/services/notification/internal/adapter/inbound/http"
	inboxhttp "go-judge-system/services/notification/internal/adapter/inbound/http/handler/inbox"
	realtimehttp "go-judge-system/services/notification/internal/adapter/inbound/http/handler/realtime"
	"go-judge-system/services/notification/internal/adapter/inbound/http/trust"
	"go-judge-system/services/notification/internal/adapter/outbound/stream"
	inboxapp "go-judge-system/services/notification/internal/application/usecase/inbox"
	realtimeapp "go-judge-system/services/notification/internal/application/usecase/realtime"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/testkit"
	"go.uber.org/zap"
)

const inboxRealtimeGatewayURI = "spiffe://astracode/fixture/gateway"

type inboxRealtimeClock struct{}

func (inboxRealtimeClock) Now() time.Time { return time.Now().UTC() }

// TestInboxRealtimeCommittedFlow requires a NEW owning-source supervisor enrollment.
// The existing Inbox/C05 grants do not authorize this group. Ordinary CI compiles
// it, then skips before any SQL, key generation or listener when unenrolled.
// It uses actual SQL/HTTP/TLS/tickets/SSE, but synthetic gateway claims and the
// existing revocation double: it is not Envoy JWT, browser, capacity or C06 evidence.
func TestInboxRealtimeCommittedFlow(t *testing.T) {
	parent, pool := invariantPool(t, false)
	if err := VerifySchema(parent, pool); err != nil {
		t.Fatal("joint fixture requires the owning schema2 runtime role")
	}
	ctx, cancel := context.WithTimeout(parent, 45*time.Second)
	t.Cleanup(cancel)
	const baseVersion int64 = 9007199254740993
	clock := inboxRealtimeClock{}
	now := clock.Now()
	actor := auth.Actor{UserID: uuid.New(), Role: auth.User,
		SessionIAT: now.Add(-time.Minute).Unix(), SessionEXP: now.Add(5 * time.Minute).Unix()}
	seedRecipientState(ctx, t, pool, actor.UserID, baseVersion)
	revocations := new(testkit.Revocations)
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal("generate ephemeral ticket key")
	}
	tickets, err := auth.NewTickets(key, "astracode/notification-service", "inbox-realtime-fixture")
	if err != nil {
		t.Fatal("construct fixture tickets")
	}
	reader := NewRevisionReader(pool)
	limits := stream.DefaultLimits()
	limits.Connections, limits.PerOwner, limits.Workers, limits.BatchSize = 2, 2, 1, 1
	hub, err := stream.NewHub(reader, clock, revocations, limits)
	if err != nil {
		t.Fatal("construct bounded fixture hub")
	}
	ticketService := realtimeapp.NewTicketService(tickets, clock, revocations)
	resolve := func(r *http.Request) trust.IngressVerifier {
		return trust.GatewayHeaders{Request: r, GatewayURI: inboxRealtimeGatewayURI, Now: clock.Now, Revocations: revocations}
	}
	service := inboxapp.NewService(NewInboxStore(pool), revocations, clock)
	gin.SetMode(gin.TestMode)
	router := notificationhttp.NewRouter(inboxhttp.NewListNotificationsHandler(service, resolve),
		inboxhttp.NewGetUnreadCountHandler(service, resolve), inboxhttp.NewMarkReadHandler(service, resolve),
		realtimehttp.NewTicketHandler(ticketService, resolve), realtimehttp.NewStreamHandler(ticketService,
			realtimeapp.NewSnapshotService(reader, clock, revocations), hub, clock, revocations, "https://fixture.astracode.test"), zap.NewNop(), nil)
	ca, gateway, wrongPeer := inboxRealtimeCertificates(t)
	server := httptest.NewUnstartedServer(router)
	server.TLS = &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: ca}
	server.StartTLS()
	client := inboxRealtimeClient(server, gateway)
	wrongClient := inboxRealtimeClient(server, wrongPeer)
	hubDone := make(chan error, 1)
	go func() { hubDone <- hub.Run(ctx) }()
	readDone := make(chan struct{}, 2)
	workers := 0
	t.Cleanup(func() {
		deadline := time.NewTimer(5 * time.Second)
		defer deadline.Stop()
		cancel()
		serverDone := make(chan struct{})
		go func() {
			server.CloseClientConnections()
			server.Close()
			client.CloseIdleConnections()
			wrongClient.CloseIdleConnections()
			close(serverDone)
		}()
		for i := 0; i < workers; i++ {
			select {
			case <-readDone:
			case <-deadline.C:
				t.Error("joint HTTP workers did not join; cleanup is unconfirmed")
				return
			}
		}
		select {
		case err := <-hubDone:
			if err != nil && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) {
				t.Error("joint hub did not stop cleanly")
			}
		case <-deadline.C:
			t.Error("joint hub did not join; cleanup is unconfirmed")
			return
		}
		select {
		case <-serverDone:
		case <-deadline.C:
			t.Error("joint server did not join; cleanup is unconfirmed")
		}
	})
	request := func(method, path, body string, want int, output any) {
		t.Helper()
		if err := inboxRealtimeJSON(ctx, client, server.URL, actor, method, path, body, want, output); err != nil {
			t.Fatal(err)
		}
	}
	var page inboxhttp.InboxPageDTO
	request(http.MethodGet, "/api/v1/notifications", "", 200, &page)
	if page.Version != strconv.FormatInt(baseVersion, 10) || page.Total != 0 || page.UnreadCount != 0 || len(page.Items) != 0 {
		t.Fatal("initial REST snapshot is not coherent")
	}
	// Real CA validation alone is insufficient: wrong verified URI plus forged
	// X-User metadata must still fail the production GatewayHeaders verifier.
	if err := inboxRealtimeJSON(ctx, wrongClient, server.URL, actor, http.MethodGet,
		"/api/v1/notifications", "", 401, nil); err != nil {
		t.Fatal(err)
	}
	type ticketData struct {
		Ticket string `json:"ticket"`
	}
	var ticket ticketData
	request(http.MethodPost, "/api/v1/notifications/events/ticket", "", 200, &ticket)
	first := inboxRealtimeOpenStream(t, ctx, client, server.URL, ticket.Ticket, "")
	initial, err := first.next()
	if err != nil || initial.kind != "notification.snapshot" || initial.version != baseVersion || initial.unread == nil || *initial.unread != 0 {
		t.Fatal("initial SQL-backed SSE snapshot disagrees with REST")
	}
	firstID := uuid.New()
	inboxRealtimeInsert(t, ctx, pool, actor.UserID, firstID)
	first.until(t, baseVersion+1)
	request(http.MethodGet, "/api/v1/notifications", "", 200, &page)
	if page.Version != strconv.FormatInt(baseVersion+1, 10) || page.Total != 1 || page.UnreadCount != 1 || len(page.Items) != 1 || page.Items[0].ID != firstID.String() {
		t.Fatal("committed insert did not converge across REST and SSE")
	}
	type readResult struct {
		state inboxhttp.ReadStateDTO
		err   error
	}
	results := make(chan readResult, 2)
	path := "/api/v1/notifications/" + firstID.String() + "/read"
	workers = 2
	for i := 0; i < workers; i++ {
		go func() {
			defer func() { readDone <- struct{}{} }()
			var state inboxhttp.ReadStateDTO
			err := inboxRealtimeJSON(ctx, client, server.URL, actor, http.MethodPatch, path, `{"is_read":true}`, 200, &state)
			results <- readResult{state, err}
		}()
	}
	var originalRead string
	for i := 0; i < workers; i++ {
		select {
		case result := <-results:
			if result.err != nil {
				t.Fatal(result.err)
			}
			if result.state.ID != firstID.String() || result.state.Version != strconv.FormatInt(baseVersion+2, 10) || result.state.UnreadCount != 0 || result.state.ReadAt == "" {
				t.Fatal("concurrent HTTP read did not preserve one transition")
			}
			if originalRead != "" && originalRead != result.state.ReadAt {
				t.Fatal("concurrent HTTP read changed the first read timestamp")
			}
			originalRead = result.state.ReadAt
		case <-ctx.Done():
			t.Fatal("concurrent HTTP read exceeded fixture deadline")
		}
	}
	first.until(t, baseVersion+2)
	first.close()
	// Missed update: fresh ticket + deliberately future Last-Event-ID must
	// return the current snapshot, without replay or another read transition.
	inboxRealtimeInsert(t, ctx, pool, actor.UserID, uuid.New())
	request(http.MethodPost, "/api/v1/notifications/events/ticket", "", 200, &ticket)
	second := inboxRealtimeOpenStream(t, ctx, client, server.URL, ticket.Ticket, "9223372036854775807")
	repaired, err := second.next()
	if err != nil || repaired.kind != "notification.snapshot" || repaired.version != baseVersion+3 || repaired.unread == nil || *repaired.unread != 1 {
		t.Fatal("reconnect did not repair the current owning snapshot")
	}
	var retry inboxhttp.ReadStateDTO
	request(http.MethodPatch, path, `{"is_read":true}`, 200, &retry)
	if retry.Version != strconv.FormatInt(baseVersion+3, 10) || retry.UnreadCount != 1 || retry.ReadAt != originalRead {
		t.Fatal("HTTP retry did not retain first read and current snapshot")
	}
	var count inboxhttp.UnreadCountDTO
	request(http.MethodGet, "/api/v1/notifications/unread-count", "", 200, &count)
	if count.Version != retry.Version || count.UnreadCount != retry.UnreadCount {
		t.Fatal("REST count and read response disagree at the same committed state")
	}
	foreign := actor
	foreign.UserID, foreign.Role = uuid.New(), auth.Admin
	if err := inboxRealtimeJSON(ctx, client, server.URL, foreign, http.MethodPatch, path, `{"is_read":true}`, 404, nil); err != nil {
		t.Fatal(err)
	}
	// A newly committed version cannot authorize output after original-session
	// revocation. The real handler must close, not deliver private changed data.
	revocations.Set(actor.SessionIAT+1, false)
	inboxRealtimeInsert(t, ctx, pool, actor.UserID, uuid.New())
	if _, err := second.next(); !errors.Is(err, io.EOF) {
		t.Fatal("revoked stream did not close before another private frame")
	}
	request(http.MethodPost, "/api/v1/notifications/events/ticket", "", 401, nil)
}

func inboxRealtimeInsert(t *testing.T, ctx context.Context, pool *pgxpool.Pool, owner, item uuid.UUID) {
	t.Helper()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal("begin fixture mutation")
	}
	defer rollback(tx)
	if _, err := lockRecipientState(ctx, tx, owner); err != nil {
		t.Fatal("lock owning recipient before mutation")
	}
	seedModerationItemTx(ctx, t, tx, owner, item, time.Now().UTC(), "9007199254740993", nil)
	if _, err := tx.Exec(ctx, `UPDATE recipient_state SET version=version+1 WHERE recipient_id=$1`, owner.String()); err != nil {
		t.Fatal("advance owning fixture version")
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal("commit owning fixture mutation")
	}
}

func inboxRealtimeJSON(ctx context.Context, client *http.Client, base string, actor auth.Actor, method, path, body string, want int, output any) error {
	req, err := http.NewRequestWithContext(ctx, method, base+path, strings.NewReader(body))
	if err != nil {
		return errors.New("construct joint REST request")
	}
	req.Header.Set("X-User-ID", actor.UserID.String())
	req.Header.Set("X-Role", string(actor.Role))
	req.Header.Set("X-Token-Iat", strconv.FormatInt(actor.SessionIAT, 10))
	req.Header.Set("X-Token-Exp", strconv.FormatInt(actor.SessionEXP, 10))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return errors.New("joint REST transport failed")
	}
	defer res.Body.Close()
	if res.StatusCode != want || res.Header.Get("Cache-Control") != "no-store" {
		return fmt.Errorf("joint REST status/cache mismatch: got %d, want %d", res.StatusCode, want)
	}
	var envelope struct {
		Code int             `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 128<<10)).Decode(&envelope); err != nil {
		return errors.New("decode joint REST envelope")
	}
	if envelope.Code != want*100 {
		return errors.New("joint REST application code mismatch")
	}
	if output != nil && json.Unmarshal(envelope.Data, output) != nil {
		return errors.New("decode joint REST data")
	}
	return nil
}

type inboxRealtimeFrame struct {
	kind    string
	version int64
	unread  *int64
}

type inboxRealtimeStream struct {
	scan   *bufio.Scanner
	close  func()
	cursor int64
}

func inboxRealtimeOpenStream(t *testing.T, ctx context.Context, client *http.Client, base, ticket, last string) *inboxRealtimeStream {
	t.Helper()
	streamCtx, cancel := context.WithCancel(ctx)
	req, err := http.NewRequestWithContext(streamCtx, http.MethodGet, base+"/events/notifications?"+url.Values{"ticket": {ticket}}.Encode(), nil)
	if err != nil {
		cancel()
		t.Fatal("construct joint stream request")
	}
	req.Header.Set("Origin", "https://fixture.astracode.test")
	if last != "" {
		req.Header.Set("Last-Event-ID", last)
	}
	res, err := client.Do(req)
	if err != nil {
		cancel()
		t.Fatal("open joint stream transport") // Never print the ticket-bearing URL.
	}
	closeStream := func() { cancel(); _ = res.Body.Close() }
	t.Cleanup(closeStream)
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") || res.Header.Get("Cache-Control") != "no-cache,no-transform" {
		t.Fatalf("joint stream status/content/cache mismatch: status=%d content=%q cache=%q", res.StatusCode, res.Header.Get("Content-Type"), res.Header.Get("Cache-Control"))
	}
	scan := bufio.NewScanner(res.Body)
	scan.Buffer(make([]byte, 512), 4096)
	return &inboxRealtimeStream{scan: scan, close: closeStream}
}

func (s *inboxRealtimeStream) next() (inboxRealtimeFrame, error) {
	var event, id, data string
	for s.scan.Scan() {
		line := s.scan.Text()
		if line == "" && data != "" {
			var payload struct {
				Version string `json:"version"`
				Unread  *int64 `json:"unread_count"`
			}
			decoder := json.NewDecoder(strings.NewReader(data))
			decoder.DisallowUnknownFields()
			if decoder.Decode(&payload) != nil || payload.Version != id {
				return inboxRealtimeFrame{}, errors.New("private or malformed stream projection")
			}
			if decoder.Decode(new(any)) != io.EOF {
				return inboxRealtimeFrame{}, errors.New("trailing stream payload")
			}
			version, err := strconv.ParseInt(id, 10, 64)
			if err != nil || version < s.cursor || version < 0 || strconv.FormatInt(version, 10) != id {
				return inboxRealtimeFrame{}, errors.New("invalid stream version")
			}
			if (event != "notification.snapshot" && event != "notification.changed") || (event == "notification.snapshot" && (payload.Unread == nil || *payload.Unread < 0)) || (event == "notification.changed" && payload.Unread != nil) {
				return inboxRealtimeFrame{}, errors.New("unexpected stream data")
			}
			s.cursor = version
			return inboxRealtimeFrame{event, version, payload.Unread}, nil
		}
		if strings.HasPrefix(line, "event: ") {
			event = strings.TrimPrefix(line, "event: ")
		} else if strings.HasPrefix(line, "id: ") {
			id = strings.TrimPrefix(line, "id: ")
		} else if strings.HasPrefix(line, "data: ") {
			if data != "" {
				return inboxRealtimeFrame{}, errors.New("unexpected multiline stream payload")
			}
			data = strings.TrimPrefix(line, "data: ")
		} else if line != "" && !strings.HasPrefix(line, ":") && !strings.HasPrefix(line, "retry:") {
			return inboxRealtimeFrame{}, errors.New("unexpected stream field")
		}
	}
	if err := s.scan.Err(); err != nil {
		return inboxRealtimeFrame{}, errors.New("joint stream read failed")
	}
	if event != "" || id != "" || data != "" {
		return inboxRealtimeFrame{}, errors.New("incomplete private stream frame")
	}
	return inboxRealtimeFrame{}, io.EOF
}

func (s *inboxRealtimeStream) until(t *testing.T, version int64) {
	t.Helper()
	for i := 0; i < 16; i++ {
		frame, err := s.next()
		if err != nil {
			t.Fatal("joint stream closed before committed version")
		}
		if frame.version >= version {
			if frame.version != version {
				t.Fatal("joint stream published a version beyond committed state")
			}
			return
		}
	}
	t.Fatal("joint stream exceeded bounded frame count")
}

func inboxRealtimeClient(server *httptest.Server, certificate tls.Certificate) *http.Client {
	client := server.Client()
	transport := client.Transport.(*http.Transport).Clone()
	transport.TLSClientConfig = transport.TLSClientConfig.Clone()
	transport.TLSClientConfig.MinVersion = tls.VersionTLS13
	transport.TLSClientConfig.Certificates = []tls.Certificate{certificate}
	transport.MaxConnsPerHost = 4
	return &http.Client{Transport: transport, Timeout: 45 * time.Second}
}

func inboxRealtimeCertificates(t *testing.T) (*x509.CertPool, tls.Certificate, tls.Certificate) {
	t.Helper()
	now := time.Now()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal("generate ephemeral client CA")
	}
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Notification disposable fixture CA"},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(10 * time.Minute), IsCA: true,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, pub, key)
	if err != nil {
		t.Fatal("sign ephemeral client CA")
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal("parse ephemeral client CA")
	}
	pool := x509.NewCertPool()
	pool.AddCert(parsed)
	issue := func(uri string, serial int64) tls.Certificate {
		pub, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal("generate ephemeral fixture client key")
		}
		identity, err := url.Parse(uri)
		if err != nil {
			t.Fatal("parse fixture identity")
		}
		leaf := &x509.Certificate{SerialNumber: big.NewInt(serial), NotBefore: ca.NotBefore, NotAfter: ca.NotAfter,
			URIs: []*url.URL{identity}, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
		encoded, err := x509.CreateCertificate(rand.Reader, leaf, parsed, pub, key)
		if err != nil {
			t.Fatal("sign ephemeral fixture client")
		}
		return tls.Certificate{Certificate: [][]byte{encoded, der}, PrivateKey: private}
	}
	return pool, issue(inboxRealtimeGatewayURI, 2), issue("spiffe://astracode/fixture/not-gateway", 3)
}
