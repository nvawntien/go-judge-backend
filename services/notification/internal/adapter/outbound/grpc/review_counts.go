package grpc

import (
	"context"
	"crypto/tls"
	"time"

	"github.com/google/uuid"
	sharedgrpc "go-judge-system/pkg/grpc"
	problemv1 "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type ReviewCounts struct {
	rpc   problemv1.ReviewDigestServiceClient
	clock entity.Clock
}

var _ digest.CountsReader = (*ReviewCounts)(nil)

// DialReviewCounts opens a private client using Notification's service certificate.
// The caller owns the connection and supplies the approved server name and trust roots.
func DialReviewCounts(target string, transport *tls.Config, clock entity.Clock) (*ReviewCounts, *grpc.ClientConn, error) {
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
	return &ReviewCounts{rpc: problemv1.NewReviewDigestServiceClient(conn), clock: clock}, conn, nil
}

func (c *ReviewCounts) Snapshot(ctx context.Context, request uuid.UUID, due time.Time) (digest.CountsEvidence, error) {
	if request == uuid.Nil {
		return digest.CountsEvidence{}, domain.ErrConflict
	}
	window, err := digest.SourceWindow(due)
	if err != nil {
		return digest.CountsEvidence{}, err
	}
	call, cancel, err := digest.SourceCallContext(ctx, c.clock, window)
	if err != nil {
		return digest.CountsEvidence{}, err
	}
	defer cancel()

	resp, err := c.rpc.GetWaitingReviewCounts(call, &problemv1.GetWaitingReviewCountsRequest{
		RequestId: request.String(), DueAt: timestamppb.New(due),
	})
	if err != nil {
		return digest.CountsEvidence{}, digestRPCError(call, err)
	}
	if err := call.Err(); err != nil {
		return digest.CountsEvidence{}, digestRPCError(call, err)
	}

	idText := resp.GetSnapshotId()
	id, err := uuid.Parse(idText)
	problems, quizzes := resp.GetProblemCount(), resp.GetQuizCount()
	if err != nil || len(idText) != 36 || id == uuid.Nil ||
		problems < 0 || quizzes < 0 || problems > digest.MaxExactCount || quizzes > digest.MaxExactCount {
		return digest.CountsEvidence{}, domain.ErrConflict
	}
	observed, expires := resp.GetObservedAt(), resp.GetExpiresAt()
	if observed.CheckValid() != nil || expires.CheckValid() != nil {
		return digest.CountsEvidence{}, domain.ErrConflict
	}
	if err := window.ValidateObservation(observed.AsTime(), expires.AsTime()); err != nil {
		return digest.CountsEvidence{}, err
	}
	if !c.clock.Now().Before(expires.AsTime()) {
		return digest.CountsEvidence{}, domain.ErrDeadline
	}
	return digest.CountsEvidence{
		CountsSnapshot: entity.CountsSnapshot{
			ID: id, RequestID: request, DueAt: due.UTC(), ExpiresAt: expires.AsTime(), Problems: problems, Quizzes: quizzes,
		},
		ObservedAt: observed.AsTime(),
	}, nil
}
