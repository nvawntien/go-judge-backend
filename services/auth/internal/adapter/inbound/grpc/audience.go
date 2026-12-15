package grpc

import (
	"context"
	pb "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/auth/internal/application/usecase/user"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"time"
)

type FollowerDirectory struct {
	pb.UnimplementedFollowerDirectoryServer
	Reader user.Audience
}

func (d *FollowerDirectory) Audience(ctx context.Context, q *pb.PublicationAuthor) (*pb.PublicationAudience, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	ids, err := d.Reader.Resolve(ctx, q.GetUserId(), time.UnixMicro(q.GetPublishedUnixMicros()))
	if err != nil {
		return nil, status.Error(codes.Unavailable, "audience unavailable")
	}
	return &pb.PublicationAudience{RecipientIds: ids}, nil
}
