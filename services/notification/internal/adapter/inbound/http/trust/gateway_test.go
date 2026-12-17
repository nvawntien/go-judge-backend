package trust_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"go-judge-system/services/notification/internal/adapter/inbound/http/trust"
	"go-judge-system/services/notification/internal/testkit"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestGatewayExpiryAndProvenance(t *testing.T) {
	uri, _ := url.Parse("spiffe://synthetic.invalid/gateway")
	leaf := &x509.Certificate{URIs: []*url.URL{uri}}
	request := func() *trust.GatewayHeaders {
		r := httptest.NewRequest("GET", "https://synthetic.invalid/api/v1/notifications", nil)
		r.Header.Set("X-User-ID", testkit.Actor().UserID.String())
		r.Header.Set("X-Role", "user")
		r.Header.Set("X-Token-Iat", "100")
		r.Header.Set("X-Token-Exp", "230")
		r.TLS = &tls.ConnectionState{VerifiedChains: [][]*x509.Certificate{{leaf}}}
		return &trust.GatewayHeaders{Request: r, GatewayURI: uri.String(), Now: func() time.Time { return time.Unix(200, 0) }, Revocations: new(testkit.Revocations)}
	}
	ctx := context.Background()
	g := request()
	if _, e := trust.Actor(ctx, g); e != nil {
		t.Fatal(e)
	}
	for _, expiry := range []string{"", "199", "200", "01", "1e3", "230.0", "230.00000000000000001", "9007199254740992", "9223372036854775808", "-1"} {
		g = request()
		g.Request.Header.Set("X-Token-Exp", expiry)
		if _, e := trust.Actor(ctx, g); e == nil {
			t.Fatal("invalid expiration", expiry)
		}
	}
	for _, change := range []func(*trust.GatewayHeaders){func(g *trust.GatewayHeaders) {
		g.Request.TLS = nil
		g.Request.RemoteAddr = "127.0.0.1:1234"
		g.Request.Header.Set("X-Forwarded-Client-Cert", "forged")
	}, func(g *trust.GatewayHeaders) {
		g.Request.TLS.VerifiedChains = nil
		g.Request.TLS.PeerCertificates = []*x509.Certificate{leaf}
	}, func(g *trust.GatewayHeaders) { g.GatewayURI = "spiffe://synthetic.invalid/wrong" }, func(g *trust.GatewayHeaders) { g.Request.Header.Add("X-Token-Exp", "9999999") }, func(g *trust.GatewayHeaders) { g.Request.Header.Set("X-Role", "contributor") }} {
		g = request()
		change(g)
		if _, e := trust.Actor(ctx, g); e == nil {
			t.Fatal("untrusted/direct/malformed identity accepted")
		}
	}
}
