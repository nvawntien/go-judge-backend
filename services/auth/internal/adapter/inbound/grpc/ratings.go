package grpc

import (
	"context"
	pb "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/auth/internal/application/usecase/user"
	"go-judge-system/services/auth/internal/domain/accountstate"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type RatingAccounts struct {
	pb.UnimplementedRatingAccountsServer
	Visibility *user.AccountVisibility
	History    *user.RatingAccountSnapshots
}

func (s *RatingAccounts) Visible(ctx context.Context, q *pb.VisibilityRequest) (*pb.VisibilityResult, error) {
	visible, err := s.Visibility.Visible(ctx, q.GetUserId())
	if err != nil {
		return nil, status.Error(codes.Unavailable, "visibility unavailable")
	}
	return &pb.VisibilityResult{Visible: visible}, nil
}
func (s *RatingAccounts) Snapshot(ctx context.Context, q *pb.RatingScope) (*pb.AccountSnapshot, error) {
	if q.GetCutoff().CheckValid() != nil {
		return nil, status.Error(codes.InvalidArgument, "cutoff required")
	}
	r, err := s.History.Snapshot(ctx, accountstate.RatingAccountRequest{ContestID: q.ContestId, RatingInputID: q.RatingInputId, SnapshotID: q.SnapshotId, Cutoff: q.Cutoff.AsTime(), Participants: q.Participants})
	if err != nil {
		return nil, status.Error(codes.Unavailable, "account history unavailable")
	}
	b := r.Request
	result := &pb.AccountSnapshot{Id: r.ID, Scope: &pb.RatingScope{ContestId: b.ContestID, RatingInputId: b.RatingInputID, SnapshotId: b.SnapshotID, Cutoff: timestamppb.New(b.Cutoff), Participants: b.Participants}, CoverageStartedAt: timestamppb.New(r.CoverageStartedAt), AccountsComplete: r.AccountsComplete}
	for _, a := range r.Accounts {
		x := &pb.AccountProof{UserId: a.UserID, Known: a.Known, Present: a.Present, Active: a.Active, Suspended: a.Suspended, Revision: a.Revision}
		if a.EffectiveAt != nil {
			x.EffectiveAt = timestamppb.New(*a.EffectiveAt)
		}
		result.Accounts = append(result.Accounts, x)
	}
	return result, nil
}
