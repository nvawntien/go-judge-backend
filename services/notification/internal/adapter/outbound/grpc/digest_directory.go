package grpc

import (
	"bytes"
	"context"
	"crypto/tls"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	sharedgrpc "go-judge-system/pkg/grpc"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type DigestDirectory struct {
	rpc   authv1.ModeratorDirectoryServiceClient
	clock entity.Clock
}

var _ digest.DirectoryReader = (*DigestDirectory)(nil)

// DialDigestDirectory opens a private client using Notification's service certificate.
// The caller owns the connection and supplies the approved server name and trust roots.
func DialDigestDirectory(target string, transport *tls.Config, clock entity.Clock) (*DigestDirectory, *grpc.ClientConn, error) {
	if transport == nil || transport.InsecureSkipVerify || transport.ServerName == "" ||
		(len(transport.Certificates) == 0 && transport.GetClientCertificate == nil) || clock == nil {
		return nil, nil, domain.ErrUnauthenticated
	}
	conn, err := sharedgrpc.NewClientConn(target,
		sharedgrpc.WithTransportCredentials(credentials.NewTLS(transport)),
		sharedgrpc.WithDialOption(grpc.WithDisableRetry()),
	)
	if err != nil {
		return nil, nil, domain.ErrUnavailable
	}
	return &DigestDirectory{rpc: authv1.NewModeratorDirectoryServiceClient(conn), clock: clock}, conn, nil
}

func (d *DigestDirectory) ListSnapshot(ctx context.Context, request, snapshot uuid.UUID, due time.Time, token string) (digest.DirectoryPage, error) {
	if request == uuid.Nil || (snapshot == uuid.Nil) != (token == "") ||
		len(token) > digest.MaxPageTokenBytes || !utf8.ValidString(token) {
		return digest.DirectoryPage{}, domain.ErrConflict
	}
	window, err := digest.SourceWindow(due)
	if err != nil {
		return digest.DirectoryPage{}, err
	}
	call, cancel, err := digest.SourceCallContext(ctx, d.clock, window)
	if err != nil {
		return digest.DirectoryPage{}, err
	}
	defer cancel()

	req := &authv1.ListDigestRecipientsRequest{
		RequestId: request.String(), DueAt: timestamppb.New(due), PageSize: digest.MaxPageSize, PageToken: token,
	}
	if snapshot != uuid.Nil {
		id := snapshot.String()
		req.SnapshotId = &id
	}
	resp, err := d.rpc.ListDigestRecipients(call, req)
	if err != nil {
		return digest.DirectoryPage{}, digestRPCError(call, err)
	}
	if err := call.Err(); err != nil {
		return digest.DirectoryPage{}, digestRPCError(call, err)
	}

	idText := resp.GetSnapshotId()
	id, err := uuid.Parse(idText)
	if err != nil || len(idText) != 36 || id == uuid.Nil || (snapshot != uuid.Nil && id != snapshot) {
		return digest.DirectoryPage{}, domain.ErrConflict
	}
	observed, expires := resp.GetObservedAt(), resp.GetExpiresAt()
	if observed.CheckValid() != nil || expires.CheckValid() != nil {
		return digest.DirectoryPage{}, domain.ErrConflict
	}
	if err := window.ValidateObservation(observed.AsTime(), expires.AsTime()); err != nil {
		return digest.DirectoryPage{}, err
	}
	if !d.clock.Now().Before(expires.AsTime()) {
		return digest.DirectoryPage{}, domain.ErrDeadline
	}

	rawIDs, next := resp.GetUserIds(), resp.GetNextPageToken()
	if len(rawIDs) > digest.MaxPageSize || len(next) > digest.MaxPageTokenBytes ||
		!utf8.ValidString(next) || (next != "" && next == token) {
		return digest.DirectoryPage{}, domain.ErrConflict
	}
	recipients := make([]uuid.UUID, 0, len(rawIDs))
	for i, raw := range rawIDs {
		recipient, err := uuid.Parse(raw)
		if err != nil || len(raw) != 36 || recipient == uuid.Nil ||
			(i > 0 && bytes.Compare(recipients[i-1][:], recipient[:]) >= 0) {
			return digest.DirectoryPage{}, domain.ErrConflict
		}
		recipients = append(recipients, recipient)
	}
	return digest.DirectoryPage{
		RecipientPage: entity.RecipientPage{
			SnapshotID: id, RequestID: request, DueAt: due.UTC(), ExpiresAt: expires.AsTime(),
			Recipients: recipients, NextToken: next, Complete: next == "",
		},
		ObservedAt: observed.AsTime(),
	}, nil
}

// Do not propagate upstream status messages or trailers, which may contain private data.
func digestRPCError(ctx context.Context, err error) error {
	if ctx.Err() == context.Canceled {
		return context.Canceled
	}
	switch status.Code(err) {
	case codes.Unauthenticated:
		return domain.ErrUnauthenticated
	case codes.PermissionDenied:
		return domain.ErrForbidden
	case codes.InvalidArgument, codes.FailedPrecondition, codes.OutOfRange:
		return domain.ErrConflict
	default:
		return domain.ErrUnavailable
	}
}
