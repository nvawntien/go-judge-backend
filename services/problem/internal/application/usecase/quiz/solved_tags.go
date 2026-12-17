package quiz

import (
	"context"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/practicehistory"
	"go-judge-system/services/problem/internal/application/port/outbound"
)

func SolvedTags(reader outbound.SolvedTags) practicehistory.ReadTags {
	return func(ctx context.Context, ids []int64, paid bool) ([]practicehistory.SolvedTag, error) {
		tracks := []contenttrack.Track{contenttrack.DSA}
		if paid {
			tracks = append(tracks, contenttrack.BeyondLeetcode)
		}
		rows, err := reader.CountVisible(ctx, ids, tracks)
		if err != nil {
			return nil, err
		}
		out := make([]practicehistory.SolvedTag, len(rows))
		for i, row := range rows {
			out[i] = practicehistory.SolvedTag(row)
		}
		return out, nil
	}
}
