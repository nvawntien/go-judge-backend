package mailtransport

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"strings"
	"testing"
	"time"
)

func fixtureCertificate(t *testing.T, match bool) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cert := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "synthetic relay"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, IsCA: true, BasicConstraintsValid: true}
	if match {
		cert.DNSNames = []string{"smtp.example.test"}
		cert.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
	} else {
		cert.DNSNames = []string{"wrong.example.test"}
	}
	der, err := x509.CreateCertificate(rand.Reader, cert, cert, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	pk, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.X509KeyPair(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk}))
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	parsed, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	pool.AddCert(parsed)
	return pair, pool
}
func tlsRelay(t *testing.T, mode string, cert tls.Certificate, stallQuit bool) (int, <-chan struct{}) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	port := ln.Addr().(*net.TCPAddr).Port
	go func() {
		defer close(done)
		defer ln.Close()
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.SetDeadline(time.Now().Add(4 * time.Second))
		config := &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12}
		if mode == "tls" {
			c = tls.Server(c, config)
			if c.(*tls.Conn).Handshake() != nil {
				return
			}
		}
		r := bufio.NewReader(c)
		_, _ = fmt.Fprint(c, "220 relay\r\n")
		for {
			line, e := r.ReadString('\n')
			if e != nil {
				return
			}
			switch {
			case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "HELO"):
				if mode == "starttls" {
					_, _ = fmt.Fprint(c, "250-local\r\n250 STARTTLS\r\n")
				} else {
					_, _ = fmt.Fprint(c, "250 local\r\n")
				}
			case strings.HasPrefix(line, "STARTTLS"):
				_, _ = fmt.Fprint(c, "220 begin TLS\r\n")
				tc := tls.Server(c, config)
				if tc.Handshake() != nil {
					return
				}
				c = tc
				r = bufio.NewReader(c)
				mode = "tls"
			case strings.HasPrefix(line, "MAIL"), strings.HasPrefix(line, "RCPT"):
				_, _ = fmt.Fprint(c, "250 ok\r\n")
			case strings.HasPrefix(line, "DATA"):
				_, _ = fmt.Fprint(c, "354 send\r\n")
				for {
					v, e := r.ReadString('\n')
					if e != nil {
						return
					}
					if v == ".\r\n" {
						break
					}
				}
				_, _ = fmt.Fprint(c, "250 accepted\r\n")
			case strings.HasPrefix(line, "QUIT"):
				if stallQuit {
					_, _ = r.ReadByte()
					return
				}
				_, _ = fmt.Fprint(c, "221 bye\r\n")
				return
			}
		}
	}()
	return port, done
}
func TestVerifiedTLSAndSTARTTLS(t *testing.T) {
	cert, roots := fixtureCertificate(t, true)
	for _, mode := range []string{"tls", "starttls"} {
		t.Run(mode, func(t *testing.T) {
			port, done := tlsRelay(t, mode, cert, false)
			r := send(context.Background(), Config{Host: "127.0.0.1", Port: port, Security: mode, Timeout: 2 * time.Second}, Envelope{From: "a@example.test", To: "b@example.test"}, []byte("Subject: test\r\n\r\nbody"), roots)
			if r.Outcome != Accepted || r.Err != nil || r.QuitErr != nil {
				t.Fatalf("exchange failed: %#v", r)
			}
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("relay leaked")
			}
		})
	}
}
func TestTLSHostnameMismatch(t *testing.T) {
	cert, roots := fixtureCertificate(t, false)
	port, done := tlsRelay(t, "tls", cert, false)
	r := send(context.Background(), Config{Host: "127.0.0.1", Port: port, Security: "tls", Timeout: time.Second}, Envelope{}, nil, roots)
	if r.Err == nil || r.Outcome != Indeterminate {
		t.Fatalf("hostname accepted: %#v", r)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("relay leaked")
	}
}
func TestTLSTimeoutDuringQuit(t *testing.T) {
	cert, roots := fixtureCertificate(t, true)
	port, done := tlsRelay(t, "tls", cert, true)
	start := time.Now()
	r := send(context.Background(), Config{Host: "127.0.0.1", Port: port, Security: "tls", Timeout: 150 * time.Millisecond}, Envelope{From: "a@example.test", To: "b@example.test"}, []byte("body"), roots)
	if r.Outcome != Accepted || r.QuitErr == nil {
		t.Fatalf("DATA evidence lost: %#v", r)
	}
	if time.Since(start) > time.Second {
		t.Fatal("TLS shutdown exceeded attempt bound")
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("relay leaked")
	}
}

func TestPinnedIPv4StillChecksServerName(t *testing.T) {
	for _, host := range []string{"smtp.example.test", "other.example.test"} {
		cert, roots := fixtureCertificate(t, true)
		port, done := tlsRelay(t, "starttls", cert, false)
		result := send(context.Background(), Config{Host: host, DialIPv4: "127.0.0.1", Port: port, Security: "starttls", Timeout: 2 * time.Second}, Envelope{From: "a@example.test", To: "b@example.test"}, []byte("Subject: test\r\n\r\nbody"), roots)
		if (result.Outcome == Accepted) != (host == "smtp.example.test") {
			t.Fatal("incorrect TLS hostname check")
		}
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Fatal("relay failed to stop")
		}
	}
}
