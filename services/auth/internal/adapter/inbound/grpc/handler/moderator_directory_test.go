package handler

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	d "go-judge-system/services/auth/internal/domain/directory"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const directoryIdentity = "spiffe://astracode/service/notification"

type directoryUseCase struct {
	calls  int
	caller string
	err    error
}

func (u *directoryUseCase) Execute(_ context.Context, caller string, r d.Request) (d.Page, error) {
	u.calls++
	u.caller = caller
	return d.Page{SnapshotID: uuid.New(), ObservedAt: r.DueAt, ExpiresAt: r.DueAt.Add(15 * time.Minute), UserIDs: []string{}}, u.err
}
func directoryPeer(identity string, verified bool) context.Context {
	u, _ := url.Parse(identity)
	state := tls.ConnectionState{HandshakeComplete: true, Version: tls.VersionTLS13}
	if verified {
		state.VerifiedChains = [][]*x509.Certificate{{{URIs: []*url.URL{u}}}}
	}
	return peer.NewContext(context.Background(), &peer.Peer{AuthInfo: credentials.TLSInfo{State: state}})
}
func TestPrivateDirectoryMethodIdentityAndConformance(t *testing.T) {
	uc := new(directoryUseCase)
	h, e := NewModeratorDirectoryHandler(uc, directoryIdentity)
	if e != nil {
		t.Fatal(e)
	}
	r := &authv1.ListDigestRecipientsRequest{RequestId: uuid.New().String(), DueAt: timestamppb.New(time.Date(2026, 12, 9, 2, 0, 0, 0, time.UTC))}
	for _, tc := range []struct {
		name string
		ctx  context.Context
		code codes.Code
	}{
		{"no_peer", context.Background(), codes.Unauthenticated},
		{"spoofed_metadata", metadata.NewIncomingContext(context.Background(), metadata.Pairs("x-service-identity", directoryIdentity)), codes.Unauthenticated},
		{"unverified_certificate", directoryPeer(directoryIdentity, false), codes.Unauthenticated},
		{"wrong_service", directoryPeer("spiffe://astracode/service/submission", true), codes.PermissionDenied},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := uc.calls
			_, e := h.ListDigestRecipients(tc.ctx, r)
			if status.Code(e) != tc.code || uc.calls != before {
				t.Fatal("identity boundary bypassed")
			}
		})
	}
	p, e := h.ListDigestRecipients(directoryPeer(directoryIdentity, true), r)
	if e != nil || uc.caller != directoryIdentity || p.SnapshotId == "" || len(p.UserIds) != 0 || p.NextPageToken != "" {
		t.Fatal("approved interface response differs")
	}
	if _, e := h.ListDigestRecipients(directoryPeer(directoryIdentity, true), nil); status.Code(e) != codes.InvalidArgument {
		t.Fatal("nil request accepted")
	}
}
func TestPrivateDirectorySanitizedErrorMapping(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code codes.Code
	}{{d.ErrInvalid, codes.InvalidArgument}, {d.ErrBinding, codes.FailedPrecondition}, {d.ErrCapacity, codes.ResourceExhausted}, {context.Canceled, codes.Canceled}, {context.DeadlineExceeded, codes.DeadlineExceeded}, {errors.New("private@example.invalid password token"), codes.Unavailable}} {
		uc := &directoryUseCase{err: tc.err}
		h, _ := NewModeratorDirectoryHandler(uc, directoryIdentity)
		_, e := h.ListDigestRecipients(directoryPeer(directoryIdentity, true), &authv1.ListDigestRecipientsRequest{DueAt: timestamppb.Now()})
		if status.Code(e) != tc.code || status.Convert(e).Message() != "directory request not completed" {
			t.Fatal("private error escaped")
		}
	}
}

func TestPrivateDirectoryRejectsIncompleteTLSState(t *testing.T) {
	usecase := new(directoryUseCase)
	handler, err := NewModeratorDirectoryHandler(usecase, directoryIdentity)
	if err != nil {
		t.Fatal(err)
	}
	uri, _ := url.Parse(directoryIdentity)
	for _, state := range []tls.ConnectionState{
		{HandshakeComplete: false, Version: tls.VersionTLS13, VerifiedChains: [][]*x509.Certificate{{{URIs: []*url.URL{uri}}}}},
		{HandshakeComplete: true, Version: tls.VersionTLS11, VerifiedChains: [][]*x509.Certificate{{{URIs: []*url.URL{uri}}}}},
		{HandshakeComplete: true, Version: tls.VersionTLS13, VerifiedChains: [][]*x509.Certificate{{}}},
	} {
		ctx := peer.NewContext(context.Background(), &peer.Peer{AuthInfo: credentials.TLSInfo{State: state}})
		if _, err := handler.ListDigestRecipients(ctx, &authv1.ListDigestRecipientsRequest{DueAt: timestamppb.Now()}); status.Code(err) != codes.Unauthenticated {
			t.Fatal("incomplete verified transport admitted")
		}
	}
	if usecase.calls != 0 {
		t.Fatal("unauthorized request reached application")
	}
}
