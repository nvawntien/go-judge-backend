package container

import (
	"context"
	"crypto/tls"
	"database/sql"
	"net/http/httptest"
	"strings"
	"testing"

	"go-judge-system/pkg/metrics"
	"go.uber.org/zap"
)

func TestComposedRouterUsesSharedMetricsAndLoopbackScrape(t *testing.T) {
	cert, ca := testCertificate(t)
	registry := metrics.New("learning-service")
	db := sql.OpenDB(startupConnector{&startupProbe{database: "learning_db", version: 42}})
	defer db.Close()
	cfg := Config{Addr: "127.0.0.1:0", ExpectedSchemaVersion: 42,
		GatewayURI: "spiffe://astracode/gateway", Logger: zap.NewNop(), Metrics: registry,
		TLS: &tls.Config{Certificates: []tls.Certificate{cert}, ClientCAs: ca, ClientAuth: tls.RequireAndVerifyClientCert}}
	server, err := NewServer(context.Background(), cfg, db, cutoffStore{})
	if err != nil {
		t.Fatal(err)
	}
	const privateID = "private-resource-identifier"
	writer := httptest.NewRecorder()
	server.Handler.ServeHTTP(writer, httptest.NewRequest("GET", "/api/v1/me/learning/roadmaps/"+privateID, nil))
	if writer.Code != 401 {
		t.Fatalf("business status %d", writer.Code)
	}
	// The registry's existing handler is mounted only on the owning loopback mux.
	scrape := httptest.NewRecorder()
	healthHandlerWithMetrics(func(context.Context) error { return nil }, registry).ServeHTTP(scrape, httptest.NewRequest("GET", "/metrics", nil))
	if scrape.Code != 200 {
		t.Fatalf("scrape status %d", scrape.Code)
	}
	text := scrape.Body.String()
	if !strings.Contains(text, `route="/api/v1/me/learning/roadmaps/:id"`) || !strings.Contains(text, "astra_http_requests_total") {
		t.Fatal("shared registry missed the trusted route inventory/completion")
	}
	if strings.Contains(text, privateID) {
		t.Fatal("metrics expose raw resource identity")
	}
	businessScrape := httptest.NewRecorder()
	server.Handler.ServeHTTP(businessScrape, httptest.NewRequest("GET", "/metrics", nil))
	if businessScrape.Code != 404 {
		t.Fatal("metrics exposed through business router")
	}
}
