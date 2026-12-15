// Package directory is the outbound Auth adapter for global score owners.
package directory

import (
	"context"
	pb "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/pkg/rankings"
	"google.golang.org/grpc"
)

type Lookup func(context.Context, *pb.RankingCandidates, ...grpc.CallOption) (*pb.RankingHandles, error)

func (lookup Lookup) Visible(ctx context.Context, ids []string) (map[string]string, error) {
	response, err := lookup(ctx, &pb.RankingCandidates{UserIds: ids})
	if err != nil || response == nil || len(response.Visible) > len(ids) {
		return nil, rankings.ErrUnavailable
	}
	names := map[string]string{}
	for _, v := range response.Visible {
		if v == nil || v.Username == "" || names[v.UserId] != "" {
			return nil, rankings.ErrUnavailable
		}
		names[v.UserId] = v.Username
	}
	return names, nil
}
