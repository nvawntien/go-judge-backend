package container

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"go-judge-system/pkg/auth"
)

// This real-process source fixture deliberately uses the UNALLOCATED candidate.
// It is not official chain activation or deployed/browser DemoA acceptance.
func TestReadingProcessCandidateFixture(t *testing.T) {
	port := os.Getenv("ASTRACODE_LEARNING_PROCESS_PGPORT")
	cachePort := os.Getenv("ASTRACODE_LEARNING_PROCESS_REDIS_PORT")
	if port == "" && cachePort == "" {
		t.Skip("requires isolated candidate process fixture")
	}
	number := func(raw string) int {
		n, e := strconv.Atoi(raw)
		if e != nil || n < 1 || n > 65535 {
			t.Fatal("invalid numeric fixture loopback port")
		}
		return n
	}
	pgPort, rPort := number(port), number(cachePort)
	dsn := fmt.Sprintf("postgres://learning_process_fixture:disposable_learning_process@127.0.0.1:%d/learning_db?sslmode=disable", pgPort)
	db, e := sql.Open("pgx", dsn)
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	_, source, _, _ := runtime.Caller(0)
	candidate, e := os.ReadFile(filepath.Join(filepath.Dir(source), "../../../../openspec/changes/add-learning-roadmaps/contracts/learning-schema.sql"))
	if e != nil {
		t.Fatal(e)
	}
	var database, role, comment string
	var version int
	var super, create bool
	e = db.QueryRow(`SELECT current_database(),current_user,shobj_description(oid,'pg_database'),current_setting('server_version_num')::int FROM pg_database WHERE datname=current_database()`).Scan(&database, &role, &comment, &version)
	if e != nil {
		t.Fatal(e)
	}
	e = db.QueryRow(`SELECT rolsuper,has_schema_privilege(current_user,'public','CREATE') FROM pg_roles WHERE rolname=current_user`).Scan(&super, &create)
	if e != nil {
		t.Fatal(e)
	}
	if database != "learning_db" || role != "learning_process_fixture" || comment != fmt.Sprintf("AstraCode disposable Learning process candidate %x", sha256.Sum256(candidate)) || version != 150006 || super || create {
		t.Fatal("not the exact isolated synthetic process fixture")
	}
	var rows int
	e = db.QueryRow(`SELECT (SELECT count(*) FROM learning_roadmaps)+(SELECT count(*) FROM learning_progress)+(SELECT count(*) FROM learning_solved_items)`).Scan(&rows)
	if e != nil || rows != 0 {
		t.Fatal("process fixture not empty")
	}
	cert, roots := testCertificate(t)
	dir := t.TempDir()
	key, e := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if e != nil {
		t.Fatal(e)
	}
	certPath, keyPath, caPath := filepath.Join(dir, "server.crt"), filepath.Join(dir, "server.key"), filepath.Join(dir, "client-ca.crt")
	for path, body := range map[string][]byte{certPath: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}), caPath: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}), keyPath: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key})} {
		if e = os.WriteFile(path, body, 0600); e != nil {
			t.Fatal(e)
		}
	}
	freeAddress := func() string {
		t.Helper()
		l, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		a := l.Addr().String()
		l.Close()
		return a
	}
	cfg := ProcessConfig{Server: Config{Addr: freeAddress(), ExpectedSchemaVersion: 1, GatewayURI: "spiffe://astracode/gateway"}, DatabaseURL: dsn, RedisURL: fmt.Sprintf("redis://127.0.0.1:%d/0", rPort), HealthAddr: freeAddress(), CertificateFile: certPath, KeyFile: keyPath, ClientCAFile: caPath}
	// Version1 here is the temp candidate filename, never a production allocation.
	healthURL, e := HealthURL(cfg.HealthAddr)
	if e != nil {
		t.Fatal(e)
	}
	healthClient := &http.Client{Timeout: 300 * time.Millisecond, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	launch := func() func() {
		t.Helper()
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan error, 1)
		go func() { done <- Run(ctx, cfg) }()
		stop := func() {
			cancel()
			select {
			case e := <-done:
				if e != nil {
					t.Error(e)
				}
			case <-time.After(6 * time.Second):
				t.Error("process shutdown exceeded bound")
			}
		}
		deadline := time.Now().Add(7 * time.Second)
		for time.Now().Before(deadline) {
			res, e := healthClient.Get(healthURL)
			if e == nil {
				res.Body.Close()
				if res.StatusCode == 200 {
					return stop
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
		stop()
		t.Fatal("candidate process never ready")
		return func() {}
	}
	stop := launch()
	defer func() {
		if stop != nil {
			stop()
		}
	}()
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}, DisableKeepAlives: true}}
	defer client.Transport.(*http.Transport).CloseIdleConnections()
	author := "00000000-0000-4000-8000-000000000010"
	learner := "00000000-0000-4000-8000-000000000020"
	premiumUntil := ""
	actor, roleName := author, "moderator"
	call := func(method, path string, body any, want int) json.RawMessage {
		t.Helper()
		var payload []byte
		if body != nil {
			var e error
			payload, e = json.Marshal(body)
			if e != nil {
				t.Fatal(e)
			}
		}
		req, e := http.NewRequest(method, "https://"+cfg.Server.Addr+path, bytes.NewReader(payload))
		if e != nil {
			t.Fatal(e)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-User-ID", actor)
		req.Header.Set("X-Role", roleName)
		if premiumUntil != "" {
			req.Header.Set("X-User-Premium-Until", premiumUntil)
		}
		req.Header.Set("X-Token-Iat", strconv.FormatInt(time.Now().Unix()-1, 10))
		req.Header.Set("X-Token-Exp", strconv.FormatInt(time.Now().Add(time.Minute).Unix(), 10))
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		var envelope struct{ Data json.RawMessage }
		e = json.NewDecoder(res.Body).Decode(&envelope)
		if e != nil {
			t.Fatal(e)
		}
		if res.StatusCode != want {
			t.Fatalf("%s %s status%d want%d", method, path, res.StatusCode, want)
		}
		return envelope.Data
	}
	var templates struct{ Items []map[string]any }
	if e = json.Unmarshal(call("GET", "/api/v1/admin/learning/templates", nil, 200), &templates); e != nil || len(templates.Items) != 3 {
		t.Fatal("real templates unavailable")
	}
	const admin = "/api/v1/admin/learning/roadmaps"
	const public = "/api/v1/learning/roadmaps"
	const personal = "/api/v1/me/learning/roadmaps"
	const id = "/data-structures"
	draft := templates.Items[2]
	call("POST", admin, draft, 201)
	draft["title"] = "Data structures lab"
	call("PUT", admin+id, draft, 200)
	actor = "00000000-0000-4000-8000-000000000030"
	call("PUT", admin+id, draft, 403)
	actor, roleName = learner, "user"
	call("GET", public+id, nil, 404)
	call("GET", personal+id, nil, 404)
	actor, roleName = author, "moderator"
	draft["published"] = true
	call("PUT", admin+id, draft, 200)
	premium := templates.Items[1]
	call("POST", admin, premium, 201)
	premium["published"] = true
	call("PUT", admin+"/os-basics", premium, 200)
	actor, roleName = learner, "user"
	if !bytes.Contains(call("GET", public, nil, 200), []byte("Data structures lab")) {
		t.Fatal("published edit absent from catalog")
	}
	const osNode = "/os-basics/nodes/processes-and-threads"
	checkAccess := func(path string, full bool) {
		t.Helper()
		body := call("GET", path, nil, 200)
		if bytes.Contains(body, []byte(`"reading":`)) != full {
			t.Fatal("unexpected reading access", path)
		}
	}
	checkAccess(personal+osNode, false)
	call("POST", personal+osNode+"/reading", map[string]any{}, 403)
	premiumUntil = strconv.FormatInt(time.Now().Add(time.Hour).Unix(), 10)
	checkAccess(public+osNode, false)
	checkAccess(personal+osNode, true)
	premiumUntil = strconv.FormatInt(time.Now().Unix(), 10)
	checkAccess(personal+osNode, false)
	call("POST", personal+osNode+"/reading", map[string]any{}, 403)
	premiumUntil = ""
	call("PUT", personal+id+"/follow", map[string]bool{"followed": true}, 200)
	mark := func(node string, status int) {
		t.Helper()
		call("POST", personal+id+"/nodes/"+node+"/reading", map[string]any{}, status)
	}
	next := func(count int, want string) {
		t.Helper()
		var result struct {
			Items []struct {
				Completed int
				Next      struct{ ID string }
			}
		}
		if err := json.Unmarshal(call("GET", "/api/v1/me/learning/continue", nil, 200), &result); err != nil || len(result.Items) != 1 || result.Items[0].Completed != count || result.Items[0].Next.ID != want {
			t.Fatalf("expected %d completed and next %s, got %+v", count, want, result)
		}
	}
	checkAccess(personal+id+"/nodes/arrays-strings", true)
	mark("arrays-strings", 200)
	next(1, "linked-lists")
	stop()
	stop = nil
	stop = launch()
	next(1, "linked-lists")
	actor = "00000000-0000-4000-8000-000000000030"
	var other struct {
		Completed int
		Followed  bool
	}
	if err := json.Unmarshal(call("GET", personal+id, nil, 200), &other); err != nil || other.Completed != 0 || other.Followed {
		t.Fatal("account progress leaked")
	}
	actor = learner
	mark("linked-lists", 200)
	next(2, "stack-queue")
	mark("trees", 409)
	mark("stack-queue", 200)
	next(3, "trees")
	mark("trees", 200)
	next(4, "")
	call("GET", public+"/dsa-foundations", nil, 404)
	noCertificate := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12}}}
	defer noCertificate.Transport.(*http.Transport).CloseIdleConnections()
	if response, e := noCertificate.Get("https://" + cfg.Server.Addr + "/api/v1/me/learning/continue"); e == nil {
		response.Body.Close()
		t.Fatal("process admitted a client without mTLS")
	}
	cache := redis.NewClient(&redis.Options{Addr: fmt.Sprintf("127.0.0.1:%d", rPort)})
	defer cache.Close()
	actor = learner
	if e = cache.Set(context.Background(), auth.LogoutAllIATKey(learner), strconv.FormatInt(time.Now().Unix()+1, 10), time.Minute).Err(); e != nil {
		t.Fatal(e)
	}
	call("GET", "/api/v1/me/learning/continue", nil, 401)
	// The fixed health listener must never forward trusted-looking business calls.
	res, e := healthClient.Get(strings.Replace(healthURL, "/readyz", "/api/v1/me/learning/continue", 1))
	if e != nil {
		t.Fatal(e)
	}
	res.Body.Close()
	if res.StatusCode != 404 {
		t.Fatal("health listener became alternate authentication path")
	}
}
