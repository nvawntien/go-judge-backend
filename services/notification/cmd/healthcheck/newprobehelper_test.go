package main

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type probePKI struct {
	ca  *x509.Certificate
	key ed25519.PrivateKey
	pem []byte
}

func newProbePKI(t *testing.T) probePKI {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, pub, key)
	if err != nil {
		t.Fatal(err)
	}
	ca, err = x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return probePKI{ca, key, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})}
}
func (p probePKI) leaf(t *testing.T, server bool) ([]byte, []byte) {
	t.Helper()
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(2), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	if server {
		cert.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		cert.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, p.ca, pub, p.key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
}
func probeFile(t *testing.T, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "material.pem")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}
func probeEnv(t *testing.T, p probePKI, target string) map[string]string {
	t.Helper()
	cert, key := p.leaf(t, false)
	return map[string]string{"NOTIFICATION_ENABLE_FEATURES": "inbox,realtime", "NOTIFICATION_HEALTH_URL": target, "NOTIFICATION_HEALTH_CA_FILE": probeFile(t, p.pem), "NOTIFICATION_HEALTH_CERT_FILE": probeFile(t, cert), "NOTIFICATION_HEALTH_KEY_FILE": probeFile(t, key)}
}
func TestProbeModes(t *testing.T) {
	for _, mode := range []string{"", "inbox,realtime", "realtime,inbox", "inbox", "all", " inbox,realtime"} {
		for _, args := range [][]string{nil, {"--snapshot"}, {"--unknown"}, {"--snapshot", "extra"}} {
			client, target, err := probeConfiguration(args, func(k string) string {
				if k == "NOTIFICATION_ENABLE_FEATURES" {
					return mode
				}
				return ""
			})
			valid := mode == "" && (len(args) == 0 || (len(args) == 1 && args[0] == "--snapshot"))
			if (err == nil) != valid {
				t.Fatalf("mode %q args %v: %v", mode, args, err)
			}
			if valid && (target != "http://127.0.0.1:8084/healthz" || client.Timeout != 2*time.Second) {
				t.Fatal("disabled semantics changed")
			}
		}
	}
}
func TestEnabledProbeValidation(t *testing.T) {
	env := probeEnv(t, newProbePKI(t), "https://127.0.0.1:8084/healthz")
	get := func(k string) string { return env[k] }
	for _, target := range []string{"http://localhost/healthz", "https:///healthz", "https://user:pass@localhost/healthz", "https://localhost/other", "https://localhost/healthz/", "https://localhost/%68ealthz", "https://localhost/healthz?", "https://localhost/healthz?q=1", "https://localhost/healthz#", "https://localhost/healthz#fragment"} {
		env["NOTIFICATION_HEALTH_URL"] = target
		if _, _, err := probeConfiguration(nil, get); err == nil {
			t.Fatalf("accepted %q", target)
		}
	}
	env["NOTIFICATION_HEALTH_URL"] = "https://127.0.0.1:8084/healthz"
	for _, name := range []string{"NOTIFICATION_HEALTH_CA_FILE", "NOTIFICATION_HEALTH_CERT_FILE", "NOTIFICATION_HEALTH_KEY_FILE"} {
		old := env[name]
		for _, value := range []string{"", filepath.Join(t.TempDir(), "missing"), probeFile(t, []byte("invalid"))} {
			env[name] = value
			if _, _, err := probeConfiguration(nil, get); err == nil {
				t.Fatal("accepted missing/invalid TLS material")
			}
		}
		env[name] = old
	}
	for _, args := range [][]string{{"--snapshot"}, {"--unknown"}, {"--snapshot", "extra"}} {
		if _, _, err := probeConfiguration(args, get); err == nil {
			t.Fatal("accepted enabled arguments")
		}
	}
}
func TestEnabledProbeMTLS(t *testing.T) {
	p := newProbePKI(t)
	for _, name := range []string{"success", "wrong server trust", "wrong hostname", "missing client", "wrong client trust", "redirect", "unavailable", "deadline", "HTTP timeout", "schema"} {
		t.Run(name, func(t *testing.T) {
			var requests, redirected atomic.Int32
			dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected.Add(1) }))
			defer dest.Close()
			cert, key := p.leaf(t, true)
			pair, err := tls.X509KeyPair(cert, key)
			if err != nil {
				t.Fatal(err)
			}
			roots := x509.NewCertPool()
			roots.AppendCertsFromPEM(p.pem)
			server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != http.MethodGet || r.URL.RequestURI() != "/healthz" || len(r.TLS.VerifiedChains) == 0 {
					t.Error("unexpected health request")
				}
				switch name {
				case "redirect":
					http.Redirect(w, r, dest.URL, http.StatusFound)
				case "unavailable":
					w.WriteHeader(503)
				case "deadline", "HTTP timeout":
					<-r.Context().Done()
				default:
					w.WriteHeader(200)
				}
			}))
			server.Config.ErrorLog = log.New(io.Discard, "", 0)
			server.TLS = &tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{pair}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots}
			server.StartTLS()
			defer server.Close()
			env := probeEnv(t, p, server.URL+"/healthz")
			switch name {
			case "wrong hostname":
				env["NOTIFICATION_HEALTH_URL"] = strings.Replace(server.URL, "127.0.0.1", "localhost", 1) + "/healthz"
			case "wrong server trust":
				env["NOTIFICATION_HEALTH_CA_FILE"] = probeFile(t, newProbePKI(t).pem)
			case "wrong client trust":
				other := probeEnv(t, newProbePKI(t), server.URL+"/healthz")
				env["NOTIFICATION_HEALTH_CERT_FILE"] = other["NOTIFICATION_HEALTH_CERT_FILE"]
				env["NOTIFICATION_HEALTH_KEY_FILE"] = other["NOTIFICATION_HEALTH_KEY_FILE"]
			}
			client, target, err := probeConfiguration(nil, func(k string) string { return env[k] })
			if err != nil {
				t.Fatal(err)
			}
			defer client.CloseIdleConnections()
			if client.Timeout != 2*time.Second {
				t.Fatal("HTTP bound changed")
			}
			if name == "missing client" {
				client.Transport.(*http.Transport).TLSClientConfig.Certificates = nil
			}
			ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
			defer cancel()
			if name == "deadline" {
				var shortCancel context.CancelFunc
				ctx, shortCancel = context.WithTimeout(ctx, 40*time.Millisecond)
				defer shortCancel()
			}
			schema := func(context.Context) error { return nil }
			if name == "schema" {
				schema = func(context.Context) error { return context.Canceled }
			}
			started := time.Now()
			err = check(ctx, client, target, schema)
			if name == "HTTP timeout" && (time.Since(started) < time.Second || time.Since(started) > 3*time.Second) {
				t.Fatal("HTTP timeout did not bound probe")
			}
			if (err == nil) != (name == "success") {
				t.Fatalf("unexpected outcome: %v", err)
			}
			if redirected.Load() != 0 {
				t.Fatal("followed redirect")
			}
			if name == "schema" && requests.Load() != 0 {
				t.Fatal("HTTP before schema success")
			}
		})
	}
}
