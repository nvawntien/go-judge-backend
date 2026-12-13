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
	"go-judge-system/services/auth/internal/application/usecase/recipient"
	d "go-judge-system/services/auth/internal/domain/emailrecipient"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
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

const emailIdentity = "spiffe://astracode.test/notification"
const emailID = "12345678-1234-4234-8234-123456789abc"
const emailAddress = "Private.Marker+tag@Example.invalid"

type emailReader func(context.Context, uuid.UUID) (d.Account, error)

func (f emailReader) LookupEmailRecipient(c context.Context, id uuid.UUID) (d.Account, error) {
	return f(c, id)
}
func emailHandler(t *testing.T, f emailReader) *EmailRecipientHandler {
	t.Helper()
	u, e := recipient.NewGetEmailRecipient(f)
	if e != nil {
		t.Fatal(e)
	}
	h, e := NewEmailRecipientHandler(u, emailIdentity)
	if e != nil {
		t.Fatal(e)
	}
	return h
}
func emailState(identity string) tls.ConnectionState {
	u, _ := url.Parse(identity)
	return tls.ConnectionState{HandshakeComplete: true, Version: tls.VersionTLS13, VerifiedChains: [][]*x509.Certificate{{{URIs: []*url.URL{u}}}}}
}
func emailPeer(s tls.ConnectionState) context.Context {
	return peer.NewContext(context.Background(), &peer.Peer{AuthInfo: credentials.TLSInfo{State: s}})
}
func emailCtx() context.Context { return emailPeer(emailState(emailIdentity)) }
func emailReq() *authv1.GetEmailRecipientRequest {
	return &authv1.GetEmailRecipientRequest{UserId: emailID}
}
func emailError(t *testing.T, r *authv1.GetEmailRecipientResponse, e error, c codes.Code) {
	t.Helper()
	if r != nil || status.Code(e) != c {
		t.Fatalf("response present=%v, code=%v; want %v", r != nil, status.Code(e), c)
	}
	if len(status.Convert(e).Details()) != 0 || strings.Contains(e.Error(), emailAddress) || strings.Contains(e.Error(), "private-cause") {
		t.Fatal("private error escaped")
	}
}
func TestEmailRecipientIdentityBeforePayload(t *testing.T) {
	var calls atomic.Int32
	h := emailHandler(t, func(context.Context, uuid.UUID) (d.Account, error) { calls.Add(1); return d.Account{}, nil })
	unverified := emailState(emailIdentity)
	unverified.PeerCertificates = unverified.VerifiedChains[0]
	unverified.VerifiedChains = nil
	wrong := emailState(emailIdentity + "-other")
	wrong.PeerCertificates = emailState(emailIdentity).VerifiedChains[0]
	issuer := emailState(emailIdentity + "-other")
	issuer.VerifiedChains[0] = append(issuer.VerifiedChains[0], emailState(emailIdentity).VerifiedChains[0][0])
	incomplete := emailState(emailIdentity)
	incomplete.HandshakeComplete = false
	old := emailState(emailIdentity)
	old.Version = tls.VersionTLS11
	for _, tc := range []struct {
		name string
		ctx  context.Context
		code codes.Code
	}{
		{"missing", context.Background(), codes.Unauthenticated},
		{"metadata spoof", metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-spiffe-id", emailIdentity, "x-user-id", emailID)), codes.Unauthenticated},
		{"unverified", emailPeer(unverified), codes.Unauthenticated},
		{"incomplete", emailPeer(incomplete), codes.Unauthenticated},
		{"old TLS", emailPeer(old), codes.Unauthenticated},
		{"empty chain", emailPeer(tls.ConnectionState{HandshakeComplete: true, Version: tls.VersionTLS12, VerifiedChains: [][]*x509.Certificate{{}}}), codes.Unauthenticated},
		{"wrong workload", emailPeer(wrong), codes.PermissionDenied},
		{"issuer SAN only", emailPeer(issuer), codes.PermissionDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, req := range []*authv1.GetEmailRecipientRequest{nil, {UserId: "invalid"}, emailReq()} {
				r, e := h.GetEmailRecipient(tc.ctx, req)
				emailError(t, r, e, tc.code)
			}
		})
	}
	if calls.Load() != 0 {
		t.Fatal("unauthorized lookup reached reader")
	}
}
func TestEmailRecipientConstructorAndUUID(t *testing.T) {
	f := emailReader(func(context.Context, uuid.UUID) (d.Account, error) {
		t.Fatal("invalid ID reached reader")
		return d.Account{}, nil
	})
	u, _ := recipient.NewGetEmailRecipient(f)
	for _, identity := range []string{"", "https://a/b", "spiffe:///b", "spiffe://a", "spiffe://user@a/b", "spiffe://a:443/b", emailIdentity + "?q=x", emailIdentity + "#x", "spiffe://a/" + strings.Repeat("x", 256)} {
		if h, e := NewEmailRecipientHandler(u, identity); h != nil || !errors.Is(e, d.ErrInvalid) {
			t.Fatal("invalid config accepted")
		}
	}
	if h, e := NewEmailRecipientHandler(nil, emailIdentity); h != nil || !errors.Is(e, d.ErrInvalid) {
		t.Fatal("nil usecase accepted")
	}
	h := emailHandler(t, f)
	for _, id := range []string{"", "invalid", uuid.Nil.String(), strings.ToUpper(emailID), strings.ReplaceAll(emailID, "-", ""), " " + emailID, "urn:uuid:" + emailID} {
		r, e := h.GetEmailRecipient(emailCtx(), &authv1.GetEmailRecipientRequest{UserId: id})
		emailError(t, r, e, codes.InvalidArgument)
	}
	r, e := h.GetEmailRecipient(emailCtx(), nil)
	emailError(t, r, e, codes.InvalidArgument)
}
func TestEmailRecipientCurrentEligibilityAndPrivacy(t *testing.T) {
	account := d.Account{Active: true, Unsuspended: true, Mailbox: emailAddress}
	var cause error
	calls := 0
	h := emailHandler(t, func(_ context.Context, id uuid.UUID) (d.Account, error) {
		calls++
		if id.String() != emailID {
			t.Fatal("wrong ID")
		}
		return account, cause
	})
	for _, address := range []string{emailAddress, "Changed@example.invalid"} {
		account.Mailbox = address
		r, e := h.GetEmailRecipient(emailCtx(), emailReq())
		if e != nil || r.GetEligible().GetAddress() != address || r.GetIneligible() != nil {
			t.Fatal("current mailbox not returned")
		}
	}
	expected := &authv1.GetEmailRecipientResponse{Result: &authv1.GetEmailRecipientResponse_Ineligible{Ineligible: &authv1.RecipientIneligible{}}}
	for _, a := range []d.Account{{}, {Active: false, Unsuspended: true, Mailbox: emailAddress}, {Active: true, Unsuspended: false, Mailbox: emailAddress}, {Mailbox: "malformed"}} {
		account = a
		r, e := h.GetEmailRecipient(emailCtx(), emailReq())
		if e != nil || !proto.Equal(r, expected) {
			t.Fatal("distinguishable ineligible response")
		}
	}
	if calls != 6 {
		t.Fatal("lookup cached")
	}
	account = d.Account{Active: true, Unsuspended: true, Mailbox: "Name <" + emailAddress + ">"}
	r, e := h.GetEmailRecipient(emailCtx(), emailReq())
	emailError(t, r, e, codes.Unavailable)
	cause = errors.New("private-cause " + emailAddress)
	r, e = h.GetEmailRecipient(emailCtx(), emailReq())
	emailError(t, r, e, codes.Unavailable)
	if status.Convert(e).Message() != "recipient request not completed" {
		t.Fatal("uncontrolled error")
	}
}

func TestEmailRecipientCancellationDeadlines(t *testing.T) {
	t.Run("already canceled", func(t *testing.T) {
		h := emailHandler(t, func(context.Context, uuid.UUID) (d.Account, error) {
			t.Fatal("canceled lookup executed")
			return d.Account{}, nil
		})
		c, cancel := context.WithCancel(emailCtx())
		cancel()
		r, e := h.GetEmailRecipient(c, emailReq())
		emailError(t, r, e, codes.Canceled)
	})
	t.Run("canceled dependency success", func(t *testing.T) {
		c, cancel := context.WithCancel(emailCtx())
		defer cancel()
		h := emailHandler(t, func(context.Context, uuid.UUID) (d.Account, error) {
			cancel()
			return d.Account{Active: true, Unsuspended: true, Mailbox: emailAddress}, nil
		})
		r, e := h.GetEmailRecipient(c, emailReq())
		emailError(t, r, e, codes.Canceled)
	})
	for _, earlier := range []bool{false, true} {
		name := "two second bound"
		if earlier {
			name = "earlier deadline"
		}
		t.Run(name, func(t *testing.T) {
			c := emailCtx()
			if earlier {
				var cancel context.CancelFunc
				c, cancel = context.WithTimeout(c, 25*time.Millisecond)
				defer cancel()
			}
			start := time.Now()
			h := emailHandler(t, func(ctx context.Context, _ uuid.UUID) (d.Account, error) {
				deadline, ok := ctx.Deadline()
				if !ok || deadline.After(start.Add(2100*time.Millisecond)) {
					t.Error("missing call bound")
				}
				if parent, ok := c.Deadline(); ok && deadline.After(parent) {
					t.Error("caller deadline lost")
				}
				<-ctx.Done()
				return d.Account{Active: true, Unsuspended: true, Mailbox: emailAddress}, nil
			})
			r, e := h.GetEmailRecipient(c, emailReq())
			emailError(t, r, e, codes.DeadlineExceeded)
		})
	}
}
func TestEmailRecipientCapacity(t *testing.T) {
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	done := make(chan error, 2)
	h := emailHandler(t, func(ctx context.Context, _ uuid.UUID) (d.Account, error) {
		entered <- struct{}{}
		select {
		case <-release:
			return d.Account{}, nil
		case <-ctx.Done():
			return d.Account{}, ctx.Err()
		}
	})
	c, cancel := context.WithTimeout(emailCtx(), time.Second)
	defer cancel()
	defer func() {
		close(release)
		for range 2 {
			if e := <-done; e != nil {
				t.Error("admitted request failed")
			}
		}
	}()
	for range 2 {
		go func() { _, e := h.GetEmailRecipient(c, emailReq()); done <- e }()
	}
	for range 2 {
		select {
		case <-entered:
		case <-c.Done():
			t.Fatal("admission blocked")
		}
	}
	r, e := h.GetEmailRecipient(c, emailReq())
	emailError(t, r, e, codes.ResourceExhausted)
}

// Exercise the generated client and actual TLS verification without external I/O.
func TestEmailRecipientMutualTLSGeneratedClient(t *testing.T) {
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
	var calls atomic.Int32
	h := emailHandler(t, func(context.Context, uuid.UUID) (d.Account, error) {
		calls.Add(1)
		return d.Account{Active: true, Unsuspended: true, Mailbox: emailAddress}, nil
	})
	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12, Certificates: []tls.Certificate{issue(2, "", true)}, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots})))
	authv1.RegisterNotificationRecipientServiceServer(server, h)
	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()
	defer func() { server.Stop(); listener.Close(); <-served }()
	for i, tc := range []struct {
		name, identity string
		certificate    bool
		code           codes.Code
	}{
		{"notification", emailIdentity, true, codes.OK},
		{"wrong verified workload", emailIdentity + "-other", true, codes.PermissionDenied},
		{"no client certificate", emailIdentity, false, codes.Unavailable},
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
			ctx = metadata.NewOutgoingContext(ctx, metadata.Pairs("x-spiffe-id", emailIdentity))
			client := authv1.NewNotificationRecipientServiceClient(conn)
			r, e := client.GetEmailRecipient(ctx, emailReq())
			if tc.code == codes.OK {
				if e != nil || r.GetEligible().GetAddress() != emailAddress {
					t.Fatal("verified generated call failed")
				}
			} else {
				emailError(t, r, e, tc.code)
			}
			if tc.certificate && tc.code != codes.OK {
				r, e = client.GetEmailRecipient(ctx, &authv1.GetEmailRecipientRequest{UserId: "invalid"})
				emailError(t, r, e, tc.code)
			}
		})
	}
	if calls.Load() != 1 {
		t.Fatal("unauthorized wire call reached reader")
	}
}
