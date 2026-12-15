package outbound

import (
	"context"
	"go-judge-system/pkg/contenttrack"
)

type SolvedTag struct {
	Slug, Name string
	Solved     int64
}
type SolvedTags interface {
	CountVisible(context.Context, []int64, []contenttrack.Track) ([]SolvedTag, error)
}
