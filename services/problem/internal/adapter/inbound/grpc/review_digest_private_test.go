package grpc

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/url"
	"os"
	"sync/atomic"
	"testing"
	"time"

	problemv1 "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/services/problem/internal/domain/reviewdigest"

	"go.uber.org/zap"
	googlegrpc "google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

// TestReviewDigestPrivateServerConformance is an explicitly opt-in private TLS
// fixture, separate from hosted direct-call adapter unit tests. Its source is
// prepared under P0-COUNTS-01; neither compilation nor a skip establishes remote
// identity, networking, runtime capacity or production transport acceptance.
func TestReviewDigestPrivateServerConformance(t *testing.T) {
	if os.Getenv("ASTRACODE_REVIEW_DIGEST_PRIVATE_CONFORMANCE") != "1" {
		t.Skip("private TLS conformance fixture requires its own authorized execution")
	}
	ca := newDigestConformanceCA(t, 1)
	otherCA := newDigestConformanceCA(t, 2)
	serverCert := ca.issue(t, 3, "", false, false)
	trusted := ca.roots()
	for _, tc := range []struct {
		name     string
		client   *tls.Certificate
		wantCode codes.Code
		wantCall bool
	}{
		{"authorized notification", digestCertificatePointer(ca.issue(t, 4, digestTestIdentity, true, false)), codes.OK, true},
		{"wrong workload", digestCertificatePointer(ca.issue(t, 5, "spiffe://astracode.test/other", true, false)), codes.PermissionDenied, false},
		{"untrusted issuer", digestCertificatePointer(otherCA.issue(t, 6, digestTestIdentity, true, false)), codes.Unavailable, false},
		{"expired certificate", digestCertificatePointer(ca.issue(t, 7, digestTestIdentity, true, true)), codes.Unavailable, false},
		{"missing client certificate", nil, codes.Unavailable, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			adapter := digestTestServer(t, func(_ context.Context, _ string, _ reviewdigest.Instant, caller string) (reviewdigest.Snapshot, error) {
				calls.Add(1)
				if caller != digestTestIdentity {
					t.Error("certificate identity was not bound to caller")
				}
				return digestTestSnapshot(), nil
			})
			listener := bufconn.Listen(64 * 1024)
			server := googlegrpc.NewServer(googlegrpc.Creds(credentials.NewTLS(&tls.Config{
				MinVersion:   tls.VersionTLS13,
				Certificates: []tls.Certificate{serverCert},
				ClientAuth:   tls.RequireAndVerifyClientCert,
				ClientCAs:    trusted,
				Time:         func() time.Time { return digestTestNow },
			})))
			problemv1.RegisterReviewDigestServiceServer(server, adapter) // test-only private listener
			serveDone := make(chan struct{})
			go func() {
				defer close(serveDone)
				_ = server.Serve(listener)
			}()
			t.Cleanup(func() {
				server.Stop()
				_ = listener.Close()
				<-serveDone
			})
			clientTLS := &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: trusted, ServerName: "digest.problem.test", Time: func() time.Time { return digestTestNow }}
			if tc.client != nil {
				clientTLS.Certificates = []tls.Certificate{*tc.client}
			}
			connection, err := googlegrpc.NewClient("passthrough:///review-digest-private-fixture", googlegrpc.WithTransportCredentials(credentials.NewTLS(clientTLS)), googlegrpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
				return listener.DialContext(ctx)
			}))
			if err != nil {
				t.Fatal(err)
			}
			defer connection.Close()
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("x-workload-id", digestTestIdentity))
			result, err := problemv1.NewReviewDigestServiceClient(connection).GetWaitingReviewCounts(ctx, digestTestRequest())
			if status.Code(err) != tc.wantCode {
				t.Fatalf("code = %v, want %v", status.Code(err), tc.wantCode)
			}
			if tc.wantCall {
				if calls.Load() != 1 || result.GetSnapshotId() != digestTestSnapshot().ID || result.GetObservedAt().GetNanos() != 123456789 {
					t.Fatal("private success did not preserve exact source evidence")
				}
				// Authorization to the counts method grants no additional RPC.
				err = connection.Invoke(ctx, "/problem.v1.ReviewDigestService/UnassignedMethod", digestTestRequest(), &problemv1.GetWaitingReviewCountsResponse{})
				if status.Code(err) != codes.Unimplemented || calls.Load() != 1 {
					t.Fatal("unassigned method entered the application")
				}
			} else if calls.Load() != 0 {
				t.Fatal("rejected transport/workload entered application")
			}
		})
	}
}

type digestConformanceCA struct {
	certificate *x509.Certificate
	key         ed25519.PrivateKey
	der         []byte
}

func newDigestConformanceCA(t *testing.T, serial int64) digestConformanceCA {
	t.Helper()
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "ephemeral digest fixture CA"},
		NotBefore: digestTestNow.Add(-24 * time.Hour), NotAfter: digestTestNow.Add(24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, public, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return digestConformanceCA{certificate: cert, key: key, der: der}
}

func (ca digestConformanceCA) issue(t *testing.T, serial int64, identity string, client, expired bool) tls.Certificate {
	t.Helper()
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: "ephemeral digest fixture workload"},
		NotBefore: digestTestNow.Add(-time.Hour), NotAfter: digestTestNow.Add(time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature,
	}
	if client {
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
		uri, err := url.Parse(identity)
		if err != nil {
			t.Fatal(err)
		}
		template.URIs = []*url.URL{uri}
	} else {
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		template.DNSNames = []string{"digest.problem.test"}
	}
	if expired {
		template.NotBefore = digestTestNow.Add(-2 * time.Hour)
		template.NotAfter = digestTestNow.Add(-time.Hour)
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca.certificate, public, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der, ca.der}, PrivateKey: key}
}

func (ca digestConformanceCA) roots() *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AddCert(ca.certificate)
	return pool
}

func digestCertificatePointer(cert tls.Certificate) *tls.Certificate { return &cert }

func TestRuntimeDigestListenerRequiresVerifiedPeerAndExposesOnlyDigest(t *testing.T) {
	ca := newDigestConformanceCA(t, 20)
	serverCert := ca.issue(t, 21, "", false, false)
	clientCert := ca.issue(t, 22, digestTestIdentity, true, false)
	roots := ca.roots()
	handler := digestTestServer(t, func(_ context.Context, _ string, _ reviewdigest.Instant, caller string) (reviewdigest.Snapshot, error) {
		if caller != digestTestIdentity {
			t.Error("Digest did not bind the verified certificate caller")
			return reviewdigest.Snapshot{}, reviewdigest.ErrUnavailable
		}
		return digestTestSnapshot(), nil
	})
	trust := &tls.Config{
		Certificates: []tls.Certificate{serverCert}, ClientCAs: roots, MinVersion: tls.VersionTLS13,
		Time: func() time.Time { return digestTestNow },
	}
	if _, err := NewPrivateReviewDigestServer("127.0.0.1:0", handler, trust, nil, nil); err == nil {
		t.Fatal("private Digest server accepted optional client verification")
	}
	trust.ClientAuth = tls.RequireAndVerifyClientCert
	server, err := NewPrivateReviewDigestServer("127.0.0.1:0", handler, trust, zap.NewNop(), nil)
	if err != nil {
		t.Fatal(err)
	}
	wire := bufconn.Listen(64 * 1024)
	done := make(chan struct{})
	go func() { defer close(done); _ = server.server.Serve(wire) }()
	t.Cleanup(func() { server.server.Stop(); _ = wire.Close(); <-done })
	client, err := googlegrpc.NewClient("passthrough:///problem-digest-runtime",
		googlegrpc.WithTransportCredentials(credentials.NewTLS(&tls.Config{
			Certificates: []tls.Certificate{clientCert}, RootCAs: roots, ServerName: "digest.problem.test",
			MinVersion: tls.VersionTLS13, Time: func() time.Time { return digestTestNow },
		})),
		googlegrpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return wire.DialContext(ctx) }),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	result, err := problemv1.NewReviewDigestServiceClient(client).GetWaitingReviewCounts(ctx, digestTestRequest())
	if err != nil || result.GetSnapshotId() != digestTestSnapshot().ID {
		t.Fatalf("wired Digest RPC result=%v err=%v", result, err)
	}
	err = client.Invoke(ctx, "/problem.v1.ProblemService/GetProblem", digestTestRequest(), &problemv1.GetWaitingReviewCountsResponse{})
	if status.Code(err) != codes.Unimplemented {
		t.Fatalf("public Problem method registered on Digest listener: %v", err)
	}
}
