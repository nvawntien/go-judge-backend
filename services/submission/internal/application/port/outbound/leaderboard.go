package outbound

import (
	"context"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/services/submission/internal/application/dto"
)

type RankedResult struct {
	UserID, Username      string
	Rank, Runtime, Memory int64
}

type LeaderboardReader interface {
	ReadBoard(context.Context, dto.BoardQuery, string, contenttrack.Track) ([]RankedResult, *dto.Comparison, error)
}

type PublicHandles interface {
	ResolveHandles(context.Context, []string) (map[string]string, error)
}
