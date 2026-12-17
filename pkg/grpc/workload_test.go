package grpc

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"net/url"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

func TestWorkloadRequiresVerifiedMethodIdentity(t *testing.T) {
	caller, _ := url.Parse("spiffe://astracode.local/problem")
	guard := workloadGuard(map[string]string{"verify": caller.String(), "admit": "spiffe://astracode.local/submission"})
	for _, tc := range []struct {
		method            string
		verified, expired bool
		want              codes.Code
	}{
		{"verify", true, false, codes.OK}, {"verify", false, false, codes.Unauthenticated}, {"admit", true, false, codes.PermissionDenied}, {"unknown", true, false, codes.PermissionDenied}, {"verify", true, true, codes.PermissionDenied},
	} {
		leaf := &x509.Certificate{URIs: []*url.URL{caller}, NotAfter: time.Now().Add(time.Hour)}
		if tc.expired {
			leaf.NotAfter = time.Now().Add(-time.Hour)
		}
		state := tls.ConnectionState{PeerCertificates: []*x509.Certificate{leaf}}
		if tc.verified {
			state.VerifiedChains = [][]*x509.Certificate{{leaf}}
		}
		ctx := peer.NewContext(t.Context(), &peer.Peer{AuthInfo: credentials.TLSInfo{State: state}})
		called := false
		_, err := guard(ctx, nil, &grpc.UnaryServerInfo{FullMethod: tc.method}, func(ctx context.Context, _ any) (any, error) {
			called = true
			if _, ok := ctx.Deadline(); !ok {
				t.Error("missing deadline")
			}
			return nil, nil
		})
		if status.Code(err) != tc.want || called != (tc.want == codes.OK) {
			t.Fatalf("%s got %v called %v", tc.method, err, called)
		}
	}
}
