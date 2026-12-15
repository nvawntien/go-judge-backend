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

func (c Client) Difficulty(ctx context.Context, item domain.Item, track contenttrack.Track, contestID string) (string, error) {
	if contestID != "" {
		if item.Kind != domain.Problem || !item.Valid() || track != contenttrack.DSA {
			return "", domain.ErrActivity
		}
		r, err := c.Owner.Check(ctx, &pb.Reference{Kind: "contest-problem", Id: item.ID, Track: string(track), ContestId: contestID})
		if err != nil {
			return "", err
		}
		if r.GetAvailable() || r.GetTrack() != "" || r.GetDifficulty() == "" {
			return "", domain.ErrNotFound
		}
		return r.Difficulty, nil
	}
	if !track.Valid() || !item.Valid() {
		return "", domain.ErrActivity
	}
	result, err := c.Owner.Check(ctx, &pb.Reference{Kind: string(item.Kind), Id: item.ID, Track: string(track)})
	if err != nil {
		return "", err
	}
	if !result.GetAvailable() || result.GetTrack() != string(track) || result.GetDifficulty() == "" {
		return "", domain.ErrNotFound
	}
	return result.Difficulty, nil
}
