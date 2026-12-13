package grpc

import (
	"context"
	"errors"
	"testing"
	"time"

	problemv1 "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/testkit"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type countsRPC func(context.Context, *problemv1.GetWaitingReviewCountsRequest) (*problemv1.GetWaitingReviewCountsResponse, error)

func (f countsRPC) GetWaitingReviewCounts(ctx context.Context, req *problemv1.GetWaitingReviewCountsRequest, _ ...grpc.CallOption) (*problemv1.GetWaitingReviewCountsResponse, error) {
	return f(ctx, req)
}

func countResponse() *problemv1.GetWaitingReviewCountsResponse {
	return &problemv1.GetWaitingReviewCountsResponse{
		SnapshotId: snapshot.String(), ObservedAt: timestamppb.New(due.Add(987654321 * time.Nanosecond)),
		ExpiresAt: timestamppb.New(due.Add(15 * time.Minute)), ProblemCount: digest.MaxExactCount, QuizCount: 3,
	}
}

func TestReviewCountsPreservesBindingAndExactObservation(t *testing.T) {
	var first *problemv1.GetWaitingReviewCountsRequest
	serverReply := countResponse()
	adapter := ReviewCounts{clock: testkit.NewClock(due), rpc: countsRPC(func(ctx context.Context, r *problemv1.GetWaitingReviewCountsRequest) (*problemv1.GetWaitingReviewCountsResponse, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > digest.CallTimeout || r.GetRequestId() != request.String() || !r.GetDueAt().AsTime().Equal(due) {
			t.Fatal("wrong request or call deadline")
		}
		if first == nil {
			first = r
			return nil, status.Error(codes.Unavailable, "private service error")
		}
		if !proto.Equal(first, r) {
			t.Fatal("lost response changed request binding")
		}
		return serverReply, nil
	})}
	if got, err := adapter.Snapshot(t.Context(), request, due); got != (digest.CountsEvidence{}) || err != domain.ErrUnavailable {
		t.Fatalf("outage = %+v, %v", got, err)
	}
	got, err := adapter.Snapshot(t.Context(), request, due)
	if err != nil || got.ID != snapshot || got.RequestID != request || !got.DueAt.Equal(due) ||
		got.Problems != digest.MaxExactCount || got.Quizzes != 3 || !got.ObservedAt.Equal(serverReply.ObservedAt.AsTime()) {
		t.Fatalf("count evidence = %+v, %v", got, err)
	}
	serverReply.ProblemCount, serverReply.QuizCount = 0, 0
	got, err = adapter.Snapshot(t.Context(), request, due)
	if err != nil || got.ID != snapshot || got.Problems != 0 || got.Quizzes != 0 {
		t.Fatalf("authoritative zero = %+v, %v", got, err)
	}
}

func TestReviewCountsFailsClosed(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*problemv1.GetWaitingReviewCountsResponse)
	}{
		{"nil observation", func(r *problemv1.GetWaitingReviewCountsResponse) { r.ObservedAt = nil }},
		{"invalid protobuf time", func(r *problemv1.GetWaitingReviewCountsResponse) { r.ObservedAt.Nanos = 1e9 }},
		{"observation before due", func(r *problemv1.GetWaitingReviewCountsResponse) {
			r.ObservedAt = timestamppb.New(due.Add(-time.Nanosecond))
		}},
		{"observation at expiry", func(r *problemv1.GetWaitingReviewCountsResponse) { r.ObservedAt = r.ExpiresAt }},
		{"wrong cutoff", func(r *problemv1.GetWaitingReviewCountsResponse) {
			r.ExpiresAt = timestamppb.New(due.Add(14 * time.Minute))
		}},
		{"non-native UUID", func(r *problemv1.GetWaitingReviewCountsResponse) { r.SnapshotId = "urn:uuid:" + snapshot.String() }},
		{"overflow", func(r *problemv1.GetWaitingReviewCountsResponse) { r.ProblemCount = 1 << 53 }},
		{"negative", func(r *problemv1.GetWaitingReviewCountsResponse) { r.QuizCount = -1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := countResponse()
			tc.change(r)
			adapter := ReviewCounts{clock: testkit.NewClock(due), rpc: countsRPC(func(context.Context, *problemv1.GetWaitingReviewCountsRequest) (*problemv1.GetWaitingReviewCountsResponse, error) {
				return r, nil
			})}
			if got, err := adapter.Snapshot(t.Context(), request, due); got != (digest.CountsEvidence{}) || !errors.Is(err, domain.ErrConflict) {
				t.Fatalf("invalid evidence = %+v, %v", got, err)
			}
		})
	}
}

func TestReviewCountsRPCStatusAndCutoff(t *testing.T) {
	for _, tc := range []struct {
		code codes.Code
		want error
	}{
		{codes.PermissionDenied, domain.ErrForbidden},
		{codes.Unauthenticated, domain.ErrUnauthenticated},
		{codes.FailedPrecondition, domain.ErrConflict},
		{codes.ResourceExhausted, domain.ErrUnavailable},
		{codes.DeadlineExceeded, domain.ErrUnavailable},
	} {
		t.Run(tc.code.String(), func(t *testing.T) {
			clock := testkit.NewClock(due)
			calls := 0
			adapter := ReviewCounts{clock: clock, rpc: countsRPC(func(context.Context, *problemv1.GetWaitingReviewCountsRequest) (*problemv1.GetWaitingReviewCountsResponse, error) {
				calls++
				return nil, status.Error(tc.code, "upstream private detail")
			})}
			if _, err := adapter.Snapshot(t.Context(), request, due); err != tc.want || calls != 1 {
				t.Fatalf("status = %v, calls = %d", err, calls)
			}
			clock.Advance(15 * time.Minute)
			if _, err := adapter.Snapshot(t.Context(), request, due); err != domain.ErrDeadline || calls != 1 {
				t.Fatalf("cutoff = %v, calls = %d", err, calls)
			}
			if _, err := adapter.Snapshot(t.Context(), request, due.Add(time.Second)); err != domain.ErrConflict || calls != 1 {
				t.Fatalf("wrong due = %v, calls = %d", err, calls)
			}
		})
	}
}
