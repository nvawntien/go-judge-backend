package grpc

import (
	"context"
	"github.com/google/uuid"
	pb "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/notification/internal/domain"
	"time"
)

type Audience struct{ Client pb.FollowerDirectoryClient }

func (a Audience) Followers(ctx context.Context, author uuid.UUID, publication time.Time) ([]uuid.UUID, error) {
	r, err := a.Client.Audience(ctx, &pb.PublicationAuthor{UserId: author.String(), PublishedUnixMicros: publication.UnixMicro()})
	if err != nil || r == nil || len(r.RecipientIds) > 1000 {
		return nil, domain.ErrUnavailable
	}
	ids := make([]uuid.UUID, 0, len(r.RecipientIds))
	for _, s := range r.RecipientIds {
		id, err := uuid.Parse(s)
		if err != nil || id.String() != s {
			return nil, domain.ErrUnavailable
		}
		ids = append(ids, id)
	}
	return ids, nil
}
