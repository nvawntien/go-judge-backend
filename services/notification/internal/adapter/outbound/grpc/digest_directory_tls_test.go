package grpc

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"math/big"
	"net"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	problemv1 "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/testkit"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	notificationID = "spiffe://test.astracode/notification"
	otherServiceID = "spiffe://test.astracode/other"
	tlsServerName  = "digest.test"
)

func TestDigestClientsUseVerifiedMTLSAndScopedMethods(t *testing.T) {
	rootTemplate := &x509.Certificate{
		SerialNumber: big.NewInt(1), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign,
	}
	root, signer := issueCertificate(t, rootTemplate, rootTemplate, nil)
	roots := x509.NewCertPool()
	roots.AddCert(root)
	serverLeaf := &x509.Certificate{
		SerialNumber: big.NewInt(2), DNSNames: []string{tlsServerName}, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	serverCert, serverKey := issueCertificate(t, serverLeaf, root, signer)
	fixedTime := func() time.Time { return due }
	server := grpc.NewServer(
		grpc.Creds(credentials.NewTLS(&tls.Config{
			MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: roots, Time: fixedTime,
			Certificates: []tls.Certificate{{Certificate: [][]byte{serverCert.Raw}, PrivateKey: serverKey}},
		})),
		grpc.UnaryInterceptor(requireDigestIdentity),
	)
	authv1.RegisterModeratorDirectoryServiceServer(server, tlsDirectory{})
	problemv1.RegisterReviewDigestServiceServer(server, tlsCounts{})
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	t.Cleanup(server.Stop)
	go func() { _ = server.Serve(listener) }()
	target := listener.Addr().String()

	clientTLS := func(serial int64, identity string) *tls.Config {
		uri, err := url.Parse(identity)
		if err != nil {
			t.Fatal(err)
		}
		leaf, key := issueCertificate(t, &x509.Certificate{
			SerialNumber: big.NewInt(serial), URIs: []*url.URL{uri},
			ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		}, root, signer)
		return &tls.Config{
			MinVersion: tls.VersionTLS13, ServerName: tlsServerName, RootCAs: roots, Time: fixedTime,
			Certificates: []tls.Certificate{{Certificate: [][]byte{leaf.Raw}, PrivateKey: key}},
		}
	}
	clock := testkit.NewClock(due)
	for _, tc := range []struct {
		name string
		tls  *tls.Config
		want error
	}{
		{"Notification certificate", clientTLS(3, notificationID), nil},
		{"wrong service certificate", clientTLS(4, otherServiceID), domain.ErrForbidden},
		{"wrong server certificate name", func() *tls.Config {
			config := clientTLS(5, notificationID)
			config.ServerName = "wrong.test"
			return config
		}(), domain.ErrUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			directory, conn, err := DialDigestDirectory(target, tc.tls, clock)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if got, err := directory.ListSnapshot(t.Context(), request, uuid.UUID{}, due, ""); err != tc.want ||
				(err == nil && !got.Complete) {
				t.Fatalf("directory authorization = %+v, %v", got, err)
			}
			counts, conn, err := DialReviewCounts(target, tc.tls, clock)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			if got, err := counts.Snapshot(t.Context(), request, due); err != tc.want || (err == nil && got.Problems != 1) {
				t.Fatalf("counts authorization = %+v, %v", got, err)
			}
		})
	}
	for _, transport := range []*tls.Config{nil, {ServerName: tlsServerName}, {InsecureSkipVerify: true}} {
		if _, _, err := DialDigestDirectory(target, transport, clock); err != domain.ErrUnauthenticated {
			t.Fatalf("invalid directory transport = %v", err)
		}
		if _, _, err := DialReviewCounts(target, transport, clock); err != domain.ErrUnauthenticated {
			t.Fatalf("invalid counts transport = %v", err)
		}
	}
}

func issueCertificate(t *testing.T, template, parent *x509.Certificate, signer ed25519.PrivateKey) (*x509.Certificate, ed25519.PrivateKey) {
	t.Helper()
	public, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template.NotBefore, template.NotAfter = due.Add(-time.Hour), due.Add(time.Hour)
	if signer == nil {
		signer = key
	}
	data, err := x509.CreateCertificate(rand.Reader, template, parent, public, signer)
	if err != nil {
		t.Fatal(err)
	}
	cert, err := x509.ParseCertificate(data)
	if err != nil {
		t.Fatal(err)
	}
	return cert, key
}

func requireDigestIdentity(ctx context.Context, req any, info *grpc.UnaryServerInfo, invoke grpc.UnaryHandler) (any, error) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "missing peer")
	}
	tlsPeer, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(tlsPeer.State.VerifiedChains) == 0 {
		return nil, status.Error(codes.Unauthenticated, "missing verified certificate")
	}
	leaf := tlsPeer.State.VerifiedChains[0][0]
	if len(leaf.URIs) != 1 || leaf.URIs[0].String() != notificationID ||
		(info.FullMethod != authv1.ModeratorDirectoryService_ListDigestRecipients_FullMethodName &&
			info.FullMethod != problemv1.ReviewDigestService_GetWaitingReviewCounts_FullMethodName) {
		return nil, status.Error(codes.PermissionDenied, "incorrect service or method")
	}
	return invoke(ctx, req)
}

type tlsDirectory struct {
	authv1.UnimplementedModeratorDirectoryServiceServer
}

func (tlsDirectory) ListDigestRecipients(context.Context, *authv1.ListDigestRecipientsRequest) (*authv1.ListDigestRecipientsResponse, error) {
	return directoryResponse(), nil
}

type tlsCounts struct {
	problemv1.UnimplementedReviewDigestServiceServer
}

func (tlsCounts) GetWaitingReviewCounts(context.Context, *problemv1.GetWaitingReviewCountsRequest) (*problemv1.GetWaitingReviewCountsResponse, error) {
	return &problemv1.GetWaitingReviewCountsResponse{
		SnapshotId: snapshot.String(), ObservedAt: timestamppb.New(due),
		ExpiresAt: timestamppb.New(due.Add(15 * time.Minute)), ProblemCount: 1,
	}, nil
}
