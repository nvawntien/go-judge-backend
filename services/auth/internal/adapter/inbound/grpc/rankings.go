package grpc

import (
	"context"
	"errors"
	"time"

	pb "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/auth/internal/application/usecase/user"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type RankingDirectory struct {
	pb.UnimplementedRankingDirectoryServer
	Reader    user.RankingDirectory
	Followers *FollowerDirectory
	Premium   *PremiumAuthority
}

func (d *RankingDirectory) ContestHandles(ctx context.Context, q *pb.RankingCandidates) (*pb.RankingHandles, error) {
	return d.read(ctx, q)
}
func (d *RankingDirectory) LearningHandles(ctx context.Context, q *pb.RankingCandidates) (*pb.RankingHandles, error) {
	return d.read(ctx, q)
}
func (d *RankingDirectory) DiscussionHandles(ctx context.Context, q *pb.RankingCandidates) (*pb.RankingHandles, error) {
	if len(q.GetUserIds()) > 21 {
		return nil, status.Error(codes.InvalidArgument, "invalid candidates")
	}
	return d.read(ctx, q)
}
func (d *RankingDirectory) read(ctx context.Context, q *pb.RankingCandidates) (*pb.RankingHandles, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	handles, err := d.Reader.Visible(ctx, q.GetUserIds())
	if errors.Is(err, user.ErrCandidates) {
		return nil, status.Error(codes.InvalidArgument, "invalid candidates")
	}
	if err != nil {
		return nil, status.Error(codes.Unavailable, "directory unavailable")
	}
	out := &pb.RankingHandles{}
	for _, id := range q.UserIds {
		if name, ok := handles[id]; ok {
			out.Visible = append(out.Visible, &pb.VisibleIdentity{UserId: id, Username: name})
		}
	}
	return out, nil
}
