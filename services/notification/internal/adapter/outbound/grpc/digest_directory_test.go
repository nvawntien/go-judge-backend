package grpc

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	authv1 "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/notification/internal/application/usecase/digest"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/testkit"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var (
	due      = time.Date(2026, 12, 8, 2, 0, 0, 0, time.UTC)
	request  = uuid.MustParse("8888fb82-bcca-4a26-a1ea-000000000001")
	snapshot = uuid.MustParse("8888fb82-bcca-4a26-a1ea-000000000002")
	first    = uuid.MustParse("8888fb82-bcca-4a26-a1ea-000000000003")
	second   = uuid.MustParse("8888fb82-bcca-4a26-a1ea-000000000004")
)

type directoryRPC func(context.Context, *authv1.ListDigestRecipientsRequest) (*authv1.ListDigestRecipientsResponse, error)

func (f directoryRPC) ListDigestRecipients(ctx context.Context, req *authv1.ListDigestRecipientsRequest, _ ...grpc.CallOption) (*authv1.ListDigestRecipientsResponse, error) {
	return f(ctx, req)
}

func directoryResponse() *authv1.ListDigestRecipientsResponse {
	return &authv1.ListDigestRecipientsResponse{SnapshotId: snapshot.String(),
		ObservedAt: timestamppb.New(due.Add(987654321 * time.Nanosecond)), ExpiresAt: timestamppb.New(due.Add(15 * time.Minute)),
	}
}

func TestDigestDirectoryBindsFirstAndContinuationPages(t *testing.T) {
	var lost *authv1.ListDigestRecipientsRequest
	adapter := DigestDirectory{clock: testkit.NewClock(due), rpc: directoryRPC(func(ctx context.Context, req *authv1.ListDigestRecipientsRequest) (*authv1.ListDigestRecipientsResponse, error) {
		deadline, ok := ctx.Deadline()
		if !ok || time.Until(deadline) > digest.CallTimeout || req.GetRequestId() != request.String() ||
			!req.GetDueAt().AsTime().Equal(due) || req.PageSize != digest.MaxPageSize {
			t.Fatal("wrong request or call deadline")
		}
		resp := directoryResponse()
		if req.PageToken == "" {
			if req.SnapshotId != nil {
				t.Fatal("first request carried a snapshot field")
			}
			resp.UserIds, resp.NextPageToken = []string{first.String()}, "token"
			return resp, nil
		}
		if req.GetSnapshotId() != snapshot.String() || req.PageToken != "token" {
			t.Fatal("continuation lost the returned snapshot and token")
		}
		if lost == nil {
			lost = req
			return nil, status.Error(codes.Unavailable, "private pager detail")
		}
		if !proto.Equal(lost, req) {
			t.Fatal("lost reply changed the continuation")
		}
		resp.UserIds = []string{second.String()}
		return resp, nil
	})}
	page, err := adapter.ListSnapshot(t.Context(), request, uuid.Nil, due, "")
	if err != nil || page.Complete || page.NextToken != "token" || page.SnapshotID != snapshot ||
		page.RequestID != request || len(page.Recipients) != 1 || page.Recipients[0] != first {
		t.Fatalf("first page = %+v, %v", page, err)
	}
	if _, err := adapter.ListSnapshot(t.Context(), request, page.SnapshotID, due, page.NextToken); err != domain.ErrUnavailable {
		t.Fatalf("lost page = %v", err)
	}
	next, err := adapter.ListSnapshot(t.Context(), request, page.SnapshotID, due, page.NextToken)
	if err != nil || !next.Complete || len(next.Recipients) != 1 || next.Recipients[0] != second ||
		!next.ObservedAt.Equal(directoryResponse().ObservedAt.AsTime()) || !next.ObservedAt.Equal(page.ObservedAt) {
		t.Fatalf("continuation = %+v, %v", next, err)
	}
}

func TestDigestDirectoryRejectsInvalidWireEvidence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*authv1.ListDigestRecipientsResponse)
	}{
		{"mixed snapshot", func(r *authv1.ListDigestRecipientsResponse) { r.SnapshotId = request.String() }},
		{"missing expiry", func(r *authv1.ListDigestRecipientsResponse) { r.ExpiresAt = nil }},
		{"duplicate recipients", func(r *authv1.ListDigestRecipientsResponse) { r.UserIds = []string{first.String(), first.String()} }},
		{"unsorted recipients", func(r *authv1.ListDigestRecipientsResponse) { r.UserIds = []string{second.String(), first.String()} }},
		{"invalid recipient", func(r *authv1.ListDigestRecipientsResponse) { r.UserIds = []string{"private invalid value"} }},
		{"oversized page", func(r *authv1.ListDigestRecipientsResponse) { r.UserIds = make([]string, 101) }},
		{"invalid token encoding", func(r *authv1.ListDigestRecipientsResponse) { r.NextPageToken = string([]byte{0xff}) }},
		{"oversized token", func(r *authv1.ListDigestRecipientsResponse) { r.NextPageToken = strings.Repeat("x", 4097) }},
		{"same token", func(r *authv1.ListDigestRecipientsResponse) { r.NextPageToken = "prior" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := directoryResponse()
			tc.change(resp)
			adapter := DigestDirectory{clock: testkit.NewClock(due), rpc: directoryRPC(func(context.Context, *authv1.ListDigestRecipientsRequest) (*authv1.ListDigestRecipientsResponse, error) {
				return resp, nil
			})}
			if page, err := adapter.ListSnapshot(t.Context(), request, snapshot, due, "prior"); page.Complete || len(page.Recipients) != 0 || err != domain.ErrConflict {
				t.Fatalf("invalid page = %+v, %v", page, err)
			}
		})
	}
}

func TestDigestDirectoryCompleteEmptyAndExpired(t *testing.T) {
	clock := testkit.NewClock(due)
	calls := 0
	adapter := DigestDirectory{clock: clock, rpc: directoryRPC(func(context.Context, *authv1.ListDigestRecipientsRequest) (*authv1.ListDigestRecipientsResponse, error) {
		calls++
		if calls == 1 {
			return directoryResponse(), nil
		}
		return nil, status.Error(codes.FailedPrecondition, "expired snapshot")
	})}
	if got, err := adapter.ListSnapshot(t.Context(), request, uuid.Nil, due, "incomplete"); got.Complete || err != domain.ErrConflict || calls != 0 {
		t.Fatalf("invalid request = %+v, %v, %d", got, err, calls)
	}
	if got, err := adapter.ListSnapshot(t.Context(), request, uuid.Nil, due, ""); !got.Complete || len(got.Recipients) != 0 || err != nil {
		t.Fatalf("complete empty = %+v, %v", got, err)
	}
	if got, err := adapter.ListSnapshot(t.Context(), request, snapshot, due, "token"); got.Complete || err != domain.ErrConflict {
		t.Fatalf("expired = %+v, %v", got, err)
	}
	clock.Advance(15 * time.Minute)
	if got, err := adapter.ListSnapshot(t.Context(), request, snapshot, due, "token"); got.Complete || err != domain.ErrDeadline || calls != 2 {
		t.Fatalf("cutoff = %+v, %v, %d", got, err, calls)
	}
}
