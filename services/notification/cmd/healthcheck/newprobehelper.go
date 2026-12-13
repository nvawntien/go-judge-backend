package main

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// probeConfiguration validates mode and arguments before any schema or HTTP work.
// Enabled probes use dedicated client credentials; they cannot attest no effects.
func probeConfiguration(args []string, getenv func(string) string) (*http.Client, string, error) {
	invalid := errors.New("invalid health probe configuration")
	mode := getenv("NOTIFICATION_ENABLE_FEATURES")
	if mode != "" && mode != "inbox,realtime" {
		return nil, "", invalid
	}
	if len(args) > 0 && (len(args) != 1 || args[0] != "--snapshot" || mode != "") {
		return nil, "", invalid
	}
	client := &http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if mode == "" {
		return client, "http://127.0.0.1:8084/healthz", nil
	}
	target := getenv("NOTIFICATION_HEALTH_URL")
	u, err := url.Parse(target)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.Path != "/healthz" || u.RawPath != "" || strings.ContainsAny(target, "?#") {
		return nil, "", invalid
	}
	caFile, certFile, keyFile := getenv("NOTIFICATION_HEALTH_CA_FILE"), getenv("NOTIFICATION_HEALTH_CERT_FILE"), getenv("NOTIFICATION_HEALTH_KEY_FILE")
	if caFile == "" || certFile == "" || keyFile == "" {
		return nil, "", invalid
	}
	ca, err := os.ReadFile(caFile)
	if err != nil {
		return nil, "", invalid
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		return nil, "", invalid
	}
	certificate, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, "", invalid
	}
	client.Transport = &http.Transport{
		TLSClientConfig:     &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, Certificates: []tls.Certificate{certificate}},
		TLSHandshakeTimeout: 2 * time.Second,
	}
	return client, target, nil
}
