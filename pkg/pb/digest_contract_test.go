package pb_test

// In-memory generated-client wire probes only. These doubles are not owning
// Auth/Problem implementations, certificate/method-ACL evidence or server readiness.
import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	authv1 "go-judge-system/pkg/pb/auth/v1"
	problemv1 "go-judge-system/pkg/pb/problem/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const (
	requestID  = "11111111-1111-4111-8111-111111111111"
	snapshotID = "22222222-2222-4222-8222-222222222222"
	recipient1 = "33333333-3333-4333-8333-333333333333"
	recipient2 = "44444444-4444-4444-8444-444444444444"
)

var due = time.Date(2026, 12, 8, 2, 0, 0, 0, time.UTC)

type digestWireDouble struct {
	authv1.UnimplementedModeratorDirectoryServiceServer
	problemv1.UnimplementedReviewDigestServiceServer
	unavailable atomic.Bool
}

func (s *digestWireDouble) ListDigestRecipients(_ context.Context, r *authv1.ListDigestRecipientsRequest) (*authv1.ListDigestRecipientsResponse, error) {
	if r.GetRequestId() != requestID || !r.GetDueAt().AsTime().Equal(due) || r.GetPageSize() != 1 {
		return nil, status.Error(codes.InvalidArgument, "fixture binding")
	}
	ids, next := []string{recipient1}, "page2"
	if r.SnapshotId != nil {
		if r.GetSnapshotId() != snapshotID || r.GetPageToken() != "page2" {
			return nil, status.Error(codes.FailedPrecondition, "fixture binding")
		}
		ids, next = []string{recipient2}, ""
	} else if r.GetPageToken() != "" {
		return nil, status.Error(codes.FailedPrecondition, "fixture first page")
	}
	return &authv1.ListDigestRecipientsResponse{SnapshotId: snapshotID, ObservedAt: timestamppb.New(due), ExpiresAt: timestamppb.New(due.Add(15 * time.Minute)), UserIds: ids, NextPageToken: next}, nil
}
func (s *digestWireDouble) GetWaitingReviewCounts(_ context.Context, r *problemv1.GetWaitingReviewCountsRequest) (*problemv1.GetWaitingReviewCountsResponse, error) {
	if r.GetRequestId() != requestID || !r.GetDueAt().AsTime().Equal(due) {
		return nil, status.Error(codes.InvalidArgument, "fixture binding")
	}
	if s.unavailable.Load() {
		return nil, status.Error(codes.Unavailable, "fixture coverage unavailable")
	}
	return &problemv1.GetWaitingReviewCountsResponse{SnapshotId: snapshotID, ObservedAt: timestamppb.New(due), ExpiresAt: timestamppb.New(due.Add(15 * time.Minute)), ProblemCount: 1<<53 - 1, QuizCount: 7}, nil
}
func TestApprovedDigestGeneratedClients(t *testing.T) {
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	double := &digestWireDouble{}
	authv1.RegisterModeratorDirectoryServiceServer(server, double)
	problemv1.RegisterReviewDigestServiceServer(server, double)
	stopped := make(chan struct{})
	go func() { defer close(stopped); _ = server.Serve(listener) }()
	t.Cleanup(func() { server.Stop(); _ = listener.Close(); <-stopped })
	conn, err := grpc.NewClient("passthrough:///digest-contract-fixture", grpc.WithTransportCredentials(insecure.NewCredentials()), grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	directory := authv1.NewModeratorDirectoryServiceClient(conn)
	first, err := directory.ListDigestRecipients(ctx, &authv1.ListDigestRecipientsRequest{RequestId: requestID, DueAt: timestamppb.New(due), PageSize: 1})
	if err != nil || first.GetSnapshotId() != snapshotID || len(first.GetUserIds()) != 1 || first.GetUserIds()[0] != recipient1 || first.GetNextPageToken() != "page2" {
		t.Fatalf("first page: %v %v", first, err)
	}
	second, err := directory.ListDigestRecipients(ctx, &authv1.ListDigestRecipientsRequest{RequestId: requestID, DueAt: timestamppb.New(due), SnapshotId: proto.String(snapshotID), PageToken: first.GetNextPageToken(), PageSize: 1})
	if err != nil || second.GetSnapshotId() != snapshotID || len(second.GetUserIds()) != 1 || second.GetUserIds()[0] != recipient2 || second.GetNextPageToken() != "" || !proto.Equal(first.GetObservedAt(), second.GetObservedAt()) || !proto.Equal(first.GetExpiresAt(), second.GetExpiresAt()) {
		t.Fatalf("second page: %v %v", second, err)
	}
	counts := problemv1.NewReviewDigestServiceClient(conn)
	request := &problemv1.GetWaitingReviewCountsRequest{RequestId: requestID, DueAt: timestamppb.New(due)}
	got, err := counts.GetWaitingReviewCounts(ctx, request)
	if err != nil || got.GetProblemCount() != 1<<53-1 || got.GetQuizCount() != 7 || !got.GetExpiresAt().AsTime().Equal(due.Add(15*time.Minute)) {
		t.Fatalf("counts precision/metadata: %v %v", got, err)
	}
	double.unavailable.Store(true)
	got, err = counts.GetWaitingReviewCounts(ctx, request)
	if status.Code(err) != codes.Unavailable || got != nil {
		t.Fatalf("unavailable became zero/success: %v %v", got, err)
	}
}
