package kafka

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"go-judge-system/pkg/config"

	"go.uber.org/zap"
)

func TestParseBrokers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  string
		want []string
	}{
		{
			name: "empty string",
			raw:  "",
			want: nil,
		},
		{
			name: "spaces only",
			raw:  "   ",
			want: nil,
		},
		{
			name: "single broker",
			raw:  "kafka:9092",
			want: []string{"kafka:9092"},
		},
		{
			name: "multiple brokers with spaces and empties",
			raw:  " kafka-1:9092, ,kafka-2:9092 , kafka-3:9092 ",
			want: []string{"kafka-1:9092", "kafka-2:9092", "kafka-3:9092"},
		},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := parseBrokers(tt.raw)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("parseBrokers() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestNewSyncProducer_EmptyBrokers(t *testing.T) {
	t.Parallel()

	_, err := NewSyncProducer(config.KafkaConfig{Brokers: ""}, zap.NewNop())
	if err == nil {
		t.Fatal("expected error for empty brokers, got nil")
	}
	if err.Error() != "kafka brokers are required" {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestConfigureTransportVerifiedMTLS(t *testing.T) {
	fixture := newKafkaTLSFixture(t)
	trustedClients := x509.NewCertPool()
	trustedClients.AddCert(fixture.ca.identity.Leaf)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(r.TLS.VerifiedChains) == 0 || r.TLS.PeerCertificates[0].Subject.CommonName != "kafka-client" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.TLS = &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{fixture.server.identity},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    trustedClients,
	}
	server.StartTLS()
	t.Cleanup(server.Close)

	for _, test := range []struct {
		name   string
		change func(*config.KafkaTLSConfig)
	}{
		{name: "trusted"},
		{name: "wrong CA", change: func(c *config.KafkaTLSConfig) { c.CAFile = fixture.otherCA.certFile }},
		{name: "wrong hostname", change: func(c *config.KafkaTLSConfig) { c.ServerName = "wrong.example" }},
		{name: "wrong client", change: func(c *config.KafkaTLSConfig) {
			c.CertFile, c.KeyFile = fixture.otherClient.certFile, fixture.otherClient.keyFile
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := fixture.config
			if test.change != nil {
				test.change(&cfg.TLS)
			}
			options := newBaseSaramaConfig()
			if err := ConfigureTransport(options, cfg); err != nil {
				t.Fatal(err)
			}
			tlsConfig := options.Net.TLS.Config
			if !options.Net.TLS.Enable || tlsConfig.MinVersion != tls.VersionTLS12 || tlsConfig.InsecureSkipVerify || tlsConfig.ServerName != cfg.TLS.ServerName {
				t.Fatal("unexpected Kafka TLS settings")
			}
			wire := &http.Transport{TLSClientConfig: tlsConfig}
			t.Cleanup(wire.CloseIdleConnections)
			client := &http.Client{Transport: wire, Timeout: 3 * time.Second}
			res, err := client.Get(server.URL)
			if res != nil {
				res.Body.Close()
			}
			if test.change == nil {
				if err != nil || res.StatusCode != http.StatusNoContent {
					t.Fatalf("trusted handshake failed: %v", err)
				}
			} else if err == nil {
				t.Fatal("TLS handshake accepted an untrusted peer")
			}
		})
	}
}

func TestConfigureTransportFailsClosedOnInvalidInputs(t *testing.T) {
	fixture := newKafkaTLSFixture(t)
	options := newBaseSaramaConfig()
	if err := ConfigureTransport(options, config.KafkaConfig{}); err != nil || options.Net.TLS.Enable || options.Net.TLS.Config != nil {
		t.Fatalf("zero TLS config changed the plaintext default: %v", err)
	}
	missingFile := filepath.Join(t.TempDir(), "missing.pem")
	invalidPEM := filepath.Join(t.TempDir(), "invalid.pem")
	if err := os.WriteFile(invalidPEM, []byte("invalid PEM"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		change func(*config.KafkaTLSConfig)
	}{
		{"disabled with inputs", func(c *config.KafkaTLSConfig) { c.Enabled = false }},
		{"CA file unset", func(c *config.KafkaTLSConfig) { c.CAFile = "" }},
		{"certificate file unset", func(c *config.KafkaTLSConfig) { c.CertFile = "" }},
		{"key file unset", func(c *config.KafkaTLSConfig) { c.KeyFile = "" }},
		{"server name unset", func(c *config.KafkaTLSConfig) { c.ServerName = " " }},
		{"CA file missing", func(c *config.KafkaTLSConfig) { c.CAFile = missingFile }},
		{"certificate file missing", func(c *config.KafkaTLSConfig) { c.CertFile = missingFile }},
		{"key file missing", func(c *config.KafkaTLSConfig) { c.KeyFile = missingFile }},
		{"invalid CA PEM", func(c *config.KafkaTLSConfig) { c.CAFile = invalidPEM }},
		{"non-CA certificate", func(c *config.KafkaTLSConfig) { c.CAFile = fixture.server.certFile }},
		{"invalid client PEM", func(c *config.KafkaTLSConfig) { c.CertFile = invalidPEM }},
		{"mismatched client key", func(c *config.KafkaTLSConfig) { c.KeyFile = fixture.otherClient.keyFile }},
	} {
		t.Run(test.name, func(t *testing.T) {
			cfg := fixture.config
			test.change(&cfg.TLS)
			options := newBaseSaramaConfig()
			if err := ConfigureTransport(options, cfg); err == nil || options.Net.TLS.Enable || options.Net.TLS.Config != nil {
				t.Fatalf("invalid TLS config was applied: %v", err)
			}
		})
	}
}

func TestKafkaConstructorsValidateTransportBeforeConnecting(t *testing.T) {
	cfg := config.KafkaConfig{
		Brokers: "invalid-endpoint", ConsumerGroup: "fixture-group",
		TLS: config.KafkaTLSConfig{Enabled: true},
	}
	want := ConfigureTransport(newBaseSaramaConfig(), cfg)
	if want == nil {
		t.Fatal("expected a transport configuration error")
	}
	if producer, err := NewSyncProducer(cfg, zap.NewNop()); producer != nil || err == nil || err.Error() != want.Error() {
		t.Fatalf("producer returned %v, want %v", err, want)
	}
	if consumer, err := NewConsumerGroup(cfg, zap.NewNop()); consumer != nil || err == nil || err.Error() != want.Error() {
		t.Fatalf("consumer returned %v, want %v", err, want)
	}
}

type kafkaTLSFixture struct {
	config                           config.KafkaConfig
	ca, otherCA, server, otherClient kafkaTLSCertificate
}

type kafkaTLSCertificate struct {
	identity          tls.Certificate
	certFile, keyFile string
}

func newKafkaTLSFixture(t *testing.T) kafkaTLSFixture {
	t.Helper()
	dir := t.TempDir()
	ca := issueKafkaTLSCertificate(t, dir, "fixture-ca", 1, nil, 0)
	otherCA := issueKafkaTLSCertificate(t, dir, "other-ca", 2, nil, 0)
	server := issueKafkaTLSCertificate(t, dir, "kafka.astracode-app.svc", 3, &ca, x509.ExtKeyUsageServerAuth)
	client := issueKafkaTLSCertificate(t, dir, "kafka-client", 4, &ca, x509.ExtKeyUsageClientAuth)
	otherClient := issueKafkaTLSCertificate(t, dir, "other-client", 5, &otherCA, x509.ExtKeyUsageClientAuth)
	return kafkaTLSFixture{
		config: config.KafkaConfig{TLS: config.KafkaTLSConfig{
			Enabled: true, CAFile: ca.certFile, CertFile: client.certFile, KeyFile: client.keyFile,
			ServerName: server.identity.Leaf.Subject.CommonName,
		}},
		ca: ca, otherCA: otherCA, server: server, otherClient: otherClient,
	}
}

func issueKafkaTLSCertificate(t *testing.T, dir, name string, serial int64, issuer *kafkaTLSCertificate, usage x509.ExtKeyUsage) kafkaTLSCertificate {
	t.Helper()
	publicKey, privateKey, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: name},
		NotBefore: time.Now().Add(-time.Minute), NotAfter: time.Now().Add(time.Hour),
		BasicConstraintsValid: true, IsCA: issuer == nil,
		KeyUsage: x509.KeyUsageDigitalSignature,
	}
	parent, signer := template, privateKey
	if issuer == nil {
		template.KeyUsage |= x509.KeyUsageCertSign
	} else {
		template.ExtKeyUsage = []x509.ExtKeyUsage{usage}
		parent, signer = issuer.identity.Leaf, issuer.identity.PrivateKey.(ed25519.PrivateKey)
	}
	if usage == x509.ExtKeyUsageServerAuth {
		template.DNSNames = []string{name}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, parent, publicKey, signer)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	key, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	certFile, keyFile := filepath.Join(dir, name+".crt"), filepath.Join(dir, name+".key")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), 0o600); err != nil {
		t.Fatal(err)
	}
	return kafkaTLSCertificate{
		identity: tls.Certificate{Certificate: [][]byte{der}, PrivateKey: privateKey, Leaf: leaf},
		certFile: certFile, keyFile: keyFile,
	}
}
