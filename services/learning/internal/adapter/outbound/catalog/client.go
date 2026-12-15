package catalog

import (
	"context"
	"go-judge-system/pkg/contenttrack"

	pb "go-judge-system/pkg/pb/learning/v1"
	"go-judge-system/services/learning/internal/domain"
)

type Client struct{ Owner pb.PracticeCatalogClient }

func (c Client) Available(ctx context.Context, item domain.Item, track contenttrack.Track) (bool, error) {
	result, err := c.Owner.Check(ctx, &pb.Reference{Kind: string(item.Kind), Id: item.ID, Track: string(track)})
	if err != nil {
		return false, err
	}
	return track.Valid() && result.GetAvailable() && (result.GetTrack() == string(track) || track == contenttrack.DSA && result.GetTrack() == ""), nil
}
