package container

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"go-judge-system/pkg/auth"
)

type cutoffStore struct {
	cutoff int64
	err    error
}

func (s cutoffStore) GetLogoutAllIAT(context.Context, string) (int64, error) { return s.cutoff, s.err }
func (s cutoffStore) SetLogoutAllIAT(context.Context, string, int64) error {
	return errors.New("unexpected mutation")
}

func TestPrivateIngressRejectsSpoofExpiredAndRevokedSessions(t *testing.T) {
	gin.SetMode(gin.TestMode)
	now := time.Unix(2000, 0)
	uri, _ := url.Parse("spiffe://astracode/gateway")
	for _, name := range []string{"valid", "plaintext", "unverified-chain", "wrong-peer", "duplicate-id", "bad-role", "missing-iat", "fractional-iat", "expired-token", "duplicate-exp", "malformed-premium", "duplicate-premium", "revoked", "revocations-down"} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "/", nil)
			req.TLS = &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{{URIs: []*url.URL{uri}}}}}
			req.Header.Set("X-User-ID", "00000000-0000-4000-8000-000000000001")
			req.Header.Set("X-Role", "user")
			req.Header.Set("X-Token-Iat", "1000")
			req.Header.Set("X-Token-Exp", "2100")
			req.Header.Set("X-User-Premium-Until", "2050")
			store := cutoffStore{}
			want := http.StatusUnauthorized
			switch name {
			case "valid":
				want = http.StatusOK
			case "plaintext":
				req.TLS = nil
			case "unverified-chain":
				req.TLS.VerifiedChains = nil
			case "wrong-peer":
				req.TLS.VerifiedChains[0][0].URIs = nil
			case "duplicate-id":
				req.Header.Add("X-User-ID", req.Header.Get("X-User-ID"))
			case "bad-role":
				req.Header.Set("X-Role", "contributor")
				want = http.StatusForbidden
			case "missing-iat":
				req.Header.Del("X-Token-Iat")
			case "fractional-iat":
				req.Header.Set("X-Token-Iat", "1000.0")
			case "expired-token":
				req.Header.Set("X-Token-Exp", "2000")
			case "duplicate-exp":
				req.Header.Add("X-Token-Exp", "2100")
			case "malformed-premium":
				req.Header.Set("X-User-Premium-Until", "2e3")
			case "duplicate-premium":
				req.Header.Add("X-User-Premium-Until", "2050")
			case "revoked":
				store.cutoff = 1000
			case "revocations-down":
				store.err = errors.New("unavailable")
				want = http.StatusInternalServerError
			}
			r := gin.New()
			r.GET("/", privateMiddleware(uri.String(), store, func() time.Time { return now }), func(c *gin.Context) {
				claims, ok := auth.GetClaims(c)
				if !ok || claims.UserID == "" || claims.PremiumUntil.Unix() != 2050 {
					t.Error("verified claims lost")
				}
				c.Status(http.StatusOK)
			})
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != want {
				t.Fatalf("status %d want %d", w.Code, want)
			}
		})
	}
}

func TestPrivateIngressRequiresAnActualVerifiedTLSClient(t *testing.T) {
	cert, pool := testCertificate(t)
	r := gin.New()
	r.GET("/", privateMiddleware("spiffe://astracode/gateway", cutoffStore{}, time.Now), func(c *gin.Context) { c.Status(http.StatusOK) })
	server := httptest.NewUnstartedServer(r)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert, MinVersion: tls.VersionTLS12}
	server.StartTLS()
	defer server.Close()
	client := server.Client()
	transport := client.Transport.(*http.Transport).Clone()
	transport.TLSClientConfig = transport.TLSClientConfig.Clone()
	transport.TLSClientConfig.Certificates = []tls.Certificate{cert}
	client.Transport = transport
	defer transport.CloseIdleConnections()
	req, _ := http.NewRequest("GET", server.URL, nil)
	req.Header.Set("X-User-ID", "00000000-0000-4000-8000-000000000001")
	req.Header.Set("X-Role", "user")
	req.Header.Set("X-Token-Iat", "1000")
	// A positive canonical future epoch is gateway-authenticated metadata.
	req.Header.Set("X-Token-Exp", strconv.FormatInt(time.Now().Add(time.Minute).Unix(), 10))
	response, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatal(response.StatusCode)
	}
	transport.TLSClientConfig.Certificates = nil
	transport.CloseIdleConnections()
	if response, err = client.Do(req); err == nil {
		response.Body.Close()
		t.Fatal("TLS accepted a client without a certificate")
	}
}

func TestCompositionRejectsMissingAllocationTLSAndUnverifiedSchema(t *testing.T) {
	cert, pool := testCertificate(t)
	db, err := sql.Open("pgx", "")
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	valid := Config{Addr: "127.0.0.1:0", ExpectedSchemaVersion: 42, GatewayURI: "spiffe://astracode/gateway", TLS: &tls.Config{Certificates: []tls.Certificate{cert}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert}}
	for _, name := range []string{"unallocated", "no-tls", "unverified-client", "no-revocations", "unverified-schema"} {
		t.Run(name, func(t *testing.T) {
			cfg := valid
			revocations := auth.LogoutAllIATStore(cutoffStore{})
			switch name {
			case "unallocated":
				cfg.ExpectedSchemaVersion = 0
			case "no-tls":
				cfg.TLS = nil
			case "unverified-client":
				cfg.TLS = cfg.TLS.Clone()
				cfg.TLS.ClientAuth = tls.NoClientCert
			case "no-revocations":
				revocations = nil
			}
			server, err := NewServer(context.Background(), cfg, db, revocations)
			if err == nil || server != nil {
				t.Fatal("unsafe composition accepted")
			}
		})
	}
}

func testCertificate(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	uri, _ := url.Parse("spiffe://astracode/gateway")
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Learning disposable TLS fixture"}, DNSNames: []string{"example.com"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}, URIs: []*url.URL{uri}, NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(parsed)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key, Leaf: parsed}, pool
}

// This driver probes startup control flow only. It is not persistence/schema
// evidence and never supplies a production migration allocation.
type startupProbe struct {
	database   string
	version    int64
	columnsErr error
}
type startupConnector struct{ p *startupProbe }

func (c startupConnector) Connect(context.Context) (driver.Conn, error) {
	return &startupConnection{c.p}, nil
}
func (c startupConnector) Driver() driver.Driver { return startupDriver{c.p} }

type startupDriver struct{ p *startupProbe }

func (d startupDriver) Open(string) (driver.Conn, error) { return &startupConnection{d.p}, nil }

type startupConnection struct{ p *startupProbe }

func (c *startupConnection) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (c *startupConnection) Close() error { return nil }
func (c *startupConnection) Begin() (driver.Tx, error) {
	return nil, errors.New("startup must not mutate schema")
}
func (c *startupConnection) QueryContext(ctx context.Context, q string, _ []driver.NamedValue) (driver.Rows, error) {
	if _, ok := ctx.Deadline(); !ok {
		return nil, errors.New("startup has no deadline")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.Contains(q, "goose_db_version") {
		return &startupRows{values: []driver.Value{c.p.database, c.p.version, true}}, nil
	}
	if c.p.columnsErr != nil {
		return nil, c.p.columnsErr
	}
	return &startupRows{done: true}, nil
}

type startupRows struct {
	values []driver.Value
	done   bool
}

func (r *startupRows) Columns() []string {
	if len(r.values) == 3 {
		return []string{"database", "version", "applied"}
	}
	return []string{"columns"}
}
func (r *startupRows) Close() error { return nil }
func (r *startupRows) Next(dst []driver.Value) error {
	if r.done {
		return io.EOF
	}
	copy(dst, r.values)
	r.done = true
	return nil
}

func TestConstructionVerifiesOwningSchemaBeforeProvidingBoundedServer(t *testing.T) {
	cert, pool := testCertificate(t)
	cfg := Config{Addr: "127.0.0.1:0", ExpectedSchemaVersion: 42, GatewayURI: "spiffe://astracode/gateway", TLS: &tls.Config{Certificates: []tls.Certificate{cert}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert}}
	for _, name := range []string{"verified", "wrong-database", "wrong-version", "missing-columns", "cancelled"} {
		t.Run(name, func(t *testing.T) {
			probe := &startupProbe{database: "learning_db", version: 42}
			switch name {
			case "wrong-database":
				probe.database = "auth_db"
			case "wrong-version":
				probe.version = 41
			case "missing-columns":
				probe.columnsErr = errors.New("missing owning columns")
			}
			db := sql.OpenDB(startupConnector{probe})
			defer db.Close()
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			if name == "cancelled" {
				cancel()
			}
			server, err := NewServer(ctx, cfg, db, cutoffStore{})
			if name != "verified" {
				if err == nil || server != nil {
					t.Fatal("unverified owning schema served traffic")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if server.Handler == nil || server.ReadHeaderTimeout <= 0 || server.ReadTimeout <= 0 || server.WriteTimeout <= 0 || server.IdleTimeout <= 0 || server.MaxHeaderBytes <= 0 {
				t.Fatal("unbounded server constructed")
			}
			if server.TLSConfig.MinVersion < tls.VersionTLS12 || server.TLSConfig.ClientAuth != tls.RequireAndVerifyClientCert || cfg.TLS.MinVersion != 0 {
				t.Fatal("server TLS weakened or caller configuration mutated")
			}
		})
	}
}
