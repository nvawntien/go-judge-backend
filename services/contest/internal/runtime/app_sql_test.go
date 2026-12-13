//go:build contest_sql

package runtime

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-judge-system/services/contest/internal/adapter/outbound/postgres"
)

func TestRuntimePostgreSQLSchemaHTTPAndShutdown(t *testing.T) {
	socket := os.Getenv("CONTEST_SQL_SOCKET")
	if os.Getenv("CONTEST_DISPOSABLE_SQL_FIXTURE") != "1" || socket == "" {
		t.Skip("requires isolated Contest PostgreSQL fixture")
	}
	if filepath.Base(socket) != "socket" || filepath.Dir(filepath.Dir(socket)) != "/tmp" || !strings.HasPrefix(filepath.Base(filepath.Dir(socket)), "astracode-contest-sql.") {
		t.Fatal("invalid fixture socket")
	}
	dsn := fmt.Sprintf("host=%s dbname=contest_db user=contest_fixture_client sslmode=disable", socket)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := postgres.VerifySchema(ctx, db); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM public.goose_db_version WHERE version_id IN (1,2) AND is_applied`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("official Goose repeated up ledger %d %v", count, err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	listener.Close()
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	done := make(chan error, 1)
	go func() { done <- Run(runCtx, Config{DatabaseURL: dsn, HTTPAddr: address}, Dependencies{}) }()
	client := &http.Client{Timeout: time.Second}
	ready := false
	for range 100 {
		response, err := client.Get("http://" + address + "/healthz")
		if err == nil {
			response.Body.Close()
			if response.StatusCode == 200 {
				ready = true
				break
			}
		}
		select {
		case err := <-done:
			t.Fatalf("runtime startup: %v", err)
		case <-time.After(20 * time.Millisecond):
		}
	}
	if !ready {
		t.Fatal("runtime did not become schema-ready")
	}
	response, err := client.Get("http://" + address + "/api/v1/contests")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 200 {
		t.Fatalf("list %d", response.StatusCode)
	}
	request, _ := http.NewRequest("POST", "http://"+address+"/api/v1/admin/contests", strings.NewReader(`{}`))
	request.Header.Set("X-User-ID", "a0000000-0000-4000-8000-000000000001")
	request.Header.Set("X-Role", "admin")
	response, err = client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != 503 {
		t.Fatalf("unconfigured direct identity trusted: %d", response.StatusCode)
	}
	stop()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("runtime did not stop")
	}
	wrongDSN := fmt.Sprintf("host=%s dbname=contest_fixture user=contest_fixture_client sslmode=disable", socket)
	if err := Run(ctx, Config{DatabaseURL: wrongDSN, HTTPAddr: address}, Dependencies{}); err == nil {
		t.Fatal("runtime started against wrong database/schema")
	}
}
