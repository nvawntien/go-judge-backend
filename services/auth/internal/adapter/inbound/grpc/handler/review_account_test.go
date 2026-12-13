package handler

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"github.com/google/uuid"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/auth/internal/application/usecase/user"
	"go-judge-system/services/auth/internal/domain/accountstate"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"math/big"
	"net"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const problemIdentity = "spiffe://astracode.test/problem"

type reviewReader func(context.Context, uuid.UUID) (accountstate.Current, time.Time, error)

func (f reviewReader) ObserveCurrentAccountState(c context.Context, id uuid.UUID) (accountstate.Current, time.Time, error) {
	return f(c, id)
}
func reviewHandler(t *testing.T, f reviewReader) *ReviewAccountHandler {
	t.Helper()
	h, e := NewReviewAccountHandler(user.NewReviewAccountObservation(f), problemIdentity)
	if e != nil {
		t.Fatal(e)
	}
	return h
}
func reviewReq() *authv1.ReviewAccountRequest {
	return &authv1.ReviewAccountRequest{RequestId: uuid.NewString(), AuthorId: uuid.NewString(), ReviewId: uuid.NewString(), RevisionId: uuid.NewString(), Purpose: accountstate.ReviewAdmissionPurpose}
}
func reviewError(t *testing.T, r *authv1.ReviewAccountResponse, e error, c codes.Code) {
	t.Helper()
	if r != nil || status.Code(e) != c {
		t.Fatalf("response present=%v code=%v want=%v", r != nil, status.Code(e), c)
	}
	if len(status.Convert(e).Details()) != 0 || strings.Contains(e.Error(), "private-cause") {
		t.Fatal("private error escaped")
	}
}
func TestReviewAccountIdentityBeforePayload(t *testing.T) {
	calls := 0
	h := reviewHandler(t, func(context.Context, uuid.UUID) (accountstate.Current, time.Time, error) {
		calls++
		return accountstate.Current{}, time.Now(), nil
	})
	unverified := emailState(problemIdentity)
	unverified.PeerCertificates = unverified.VerifiedChains[0]
	unverified.VerifiedChains = nil
	incomplete := emailState(problemIdentity)
	incomplete.HandshakeComplete = false
	old := emailState(problemIdentity)
	old.Version = tls.VersionTLS11
	issuer := emailState(problemIdentity + "-other")
	issuer.VerifiedChains[0] = append(issuer.VerifiedChains[0], emailState(problemIdentity).VerifiedChains[0][0])
	for _, tc := range []struct {
		ctx  context.Context
		code codes.Code
	}{
		{context.Background(), codes.Unauthenticated}, {emailPeer(unverified), codes.Unauthenticated}, {emailPeer(incomplete), codes.Unauthenticated}, {emailPeer(old), codes.Unauthenticated}, {emailPeer(emailState(problemIdentity + "-other")), codes.PermissionDenied}, {emailPeer(issuer), codes.PermissionDenied},
	} {
		for _, req := range []*authv1.ReviewAccountRequest{nil, {}, reviewReq()} {
			r, e := h.ObserveAccount(tc.ctx, req)
			reviewError(t, r, e, tc.code)
		}
	}
	if calls != 0 {
		t.Fatal("unauthorized read")
	}
}
func TestReviewAccountBindingStateAndFailures(t *testing.T) {
	req := reviewReq()
	stamp := time.Date(2026, 12, 12, 5, 0, 0, 123456789, time.FixedZone("fixture", 3600))
	state := accountstate.Current{Known: true, Active: true}
	var cause error
	calls := 0
	h := reviewHandler(t, func(_ context.Context, id uuid.UUID) (accountstate.Current, time.Time, error) {
		calls++
		if id.String() != req.AuthorId {
			t.Fatal("wrong account")
		}
		return state, stamp, cause
	})
	for _, want := range []bool{true, false, false} {
		r, e := h.ObserveAccount(emailPeer(emailState(problemIdentity)), req)
		if e != nil || r.Eligible != want || !proto.Equal(r.OriginalRequest, req) || !r.ObservedAt.AsTime().Equal(stamp) || r.ObservedAt.Nanos != 123456789 {
			t.Fatal("binding/state/time changed")
		}
		state = accountstate.Current{Known: true, Active: true, Suspended: true}
	}
	if calls != 3 {
		t.Fatal("cached observation")
	}
	cause = errors.New("private-cause")
	r, e := h.ObserveAccount(emailPeer(emailState(problemIdentity)), req)
	reviewError(t, r, e, codes.Unavailable)
	cause = nil
	for _, bad := range []time.Time{{}, time.Date(10000, 1, 1, 0, 0, 0, 0, time.UTC)} {
		stamp = bad
		r, e = h.ObserveAccount(emailPeer(emailState(problemIdentity)), req)
		reviewError(t, r, e, codes.Unavailable)
	}
}
func TestReviewAccountInvalidBindingAndConfiguration(t *testing.T) {
	h := reviewHandler(t, func(context.Context, uuid.UUID) (accountstate.Current, time.Time, error) {
		t.Fatal("invalid binding reached source")
		return accountstate.Current{}, time.Time{}, nil
	})
	for _, edit := range []func(*authv1.ReviewAccountRequest){func(r *authv1.ReviewAccountRequest) { r.RequestId = "" }, func(r *authv1.ReviewAccountRequest) { r.AuthorId = uuid.Nil.String() }, func(r *authv1.ReviewAccountRequest) { r.ReviewId = strings.ToUpper(emailID) }, func(r *authv1.ReviewAccountRequest) { r.RevisionId = "urn:uuid:" + emailID }, func(r *authv1.ReviewAccountRequest) { r.Purpose = "other" }} {
		req := reviewReq()
		edit(req)
		r, e := h.ObserveAccount(emailPeer(emailState(problemIdentity)), req)
		reviewError(t, r, e, codes.InvalidArgument)
	}
	r, e := h.ObserveAccount(emailPeer(emailState(problemIdentity)), nil)
	reviewError(t, r, e, codes.InvalidArgument)
	for _, identity := range []string{"", "https://a/b", "spiffe:///b", "spiffe://a", "spiffe://user@a/b", "spiffe://a:443/b", problemIdentity + "?q=x", problemIdentity + "#x"} {
		if got, e := NewReviewAccountHandler(user.NewReviewAccountObservation(nil), identity); got != nil || e == nil {
			t.Fatal("invalid identity accepted")
		}
	}
	if got, e := NewReviewAccountHandler(nil, problemIdentity); got != nil || e == nil {
		t.Fatal("nil usecase accepted")
	}
}
func TestReviewAccountCancellationAndBudgets(t *testing.T) {
	for _, earlier := range []bool{false, true} {
		t.Run(map[bool]string{false: "two seconds", true: "earlier"}[earlier], func(t *testing.T) {
			ctx := emailPeer(emailState(problemIdentity))
			if earlier {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 20*time.Millisecond)
				defer cancel()
			}
			h := reviewHandler(t, func(c context.Context, _ uuid.UUID) (accountstate.Current, time.Time, error) {
				d, ok := c.Deadline()
				if !ok || time.Until(d) > 2*time.Second {
					t.Fatal("missing budget")
				}
				if p, ok := ctx.Deadline(); ok && d.After(p) {
					t.Fatal("extended budget")
				}
				<-c.Done()
				return accountstate.Current{Known: true, Active: true}, time.Now(), nil
			})
			r, e := h.ObserveAccount(ctx, reviewReq())
			reviewError(t, r, e, codes.DeadlineExceeded)
		})
	}
	ctx, cancel := context.WithCancel(emailPeer(emailState(problemIdentity)))
	h := reviewHandler(t, func(context.Context, uuid.UUID) (accountstate.Current, time.Time, error) {
		cancel()
		return accountstate.Current{Known: true, Active: true}, time.Now(), nil
	})
	r, e := h.ObserveAccount(ctx, reviewReq())
	reviewError(t, r, e, codes.Canceled)
	r, e = h.ObserveAccount(ctx, reviewReq())
	reviewError(t, r, e, codes.Canceled)
}

func TestReviewAccountMutualTLSGeneratedClient(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	caTemplate := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	caDER, err := x509.CreateCertificate(rand.Reader, caTemplate, caTemplate, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	ca, err := x509.ParseCertificate(caDER)
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(ca)
	issue := func(serial int64, identity string, server bool) tls.Certificate {
		t.Helper()
		leafKey, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if e != nil {
			t.Fatal(e)
		}
		leaf := &x509.Certificate{SerialNumber: big.NewInt(serial), NotBefore: ca.NotBefore, NotAfter: ca.NotAfter, KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
		if server {
			leaf.DNSNames = []string{"auth.test"}
			leaf.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		} else {
			u, _ := url.Parse(identity)
			leaf.URIs = []*url.URL{u}
		}
		der, e := x509.CreateCertificate(rand.Reader, leaf, ca, &leafKey.PublicKey, key)
		if e != nil {
			t.Fatal(e)
		}
		return tls.Certificate{Certificate: [][]byte{der, caDER}, PrivateKey: leafKey}
	}
	request := reviewReq()
	stamp := time.Date(2026, 12, 12, 5, 0, 0, 123456789, time.UTC)
	var calls atomic.Int32
	h := reviewHandler(t, func(context.Context, uuid.UUID) (accountstate.Current, time.Time, error) {
		calls.Add(1)
		return accountstate.Current{Known: true, Active: true}, stamp, nil
	})
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{issue(2, "", true)}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots})))
	authv1.RegisterReviewAccountServiceServer(server, h)
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	defer func() { server.Stop(); listener.Close(); <-served }()
	for i, tc := range []struct {
		name, identity string
		certificate    bool
		code           codes.Code
	}{
		{"problem", problemIdentity, true, codes.OK},
		{"wrong verified workload", problemIdentity + "-other", true, codes.PermissionDenied},
		{"no client certificate", problemIdentity, false, codes.Unavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: roots, ServerName: "auth.test"}
			if tc.certificate {
				config.Certificates = []tls.Certificate{issue(int64(3+i), tc.identity, false)}
			}
			conn, e := grpc.NewClient("passthrough:///auth.test", grpc.WithTransportCredentials(credentials.NewTLS(config)), grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) { return listener.Dial() }))
			if e != nil {
				t.Fatal(e)
			}
			defer conn.Close()
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("x-spiffe-id", problemIdentity))
			client := authv1.NewReviewAccountServiceClient(conn)
			r, e := client.ObserveAccount(ctx, request)
			if tc.code == codes.OK {
				if e != nil || !r.GetEligible() || !proto.Equal(r.GetOriginalRequest(), request) || !r.GetObservedAt().AsTime().Equal(stamp) {
					t.Fatal("verified generated call failed")
				}
			} else {
				reviewError(t, r, e, tc.code)
			}
			if tc.certificate && tc.code != codes.OK {
				r, e = client.ObserveAccount(ctx, &authv1.ReviewAccountRequest{AuthorId: "invalid"})
				reviewError(t, r, e, tc.code)
			}
		})
	}
	if calls.Load() != 1 {
		t.Fatal("unauthorized wire call reached reader")
	}
}
