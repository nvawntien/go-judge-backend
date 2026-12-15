package user

import (
	"context"
	"errors"
	"go-judge-system/pkg/rankings"
)

type PublicDirectory interface {
	PublicHandles(context.Context, []string) (map[string]string, error)
}
type RankingDirectory struct{ Accounts PublicDirectory }

var ErrCandidates = errors.New("invalid ranking candidates")

func (d RankingDirectory) Visible(ctx context.Context, ids []string) (map[string]string, error) {
	if len(ids) == 0 || len(ids) > rankings.MaxCandidates {
		return nil, ErrCandidates
	}
	requested := map[string]bool{}
	for _, id := range ids {
		if !rankings.ValidID(id) || requested[id] {
			return nil, ErrCandidates
		}
		requested[id] = true
	}
	handles, err := d.Accounts.PublicHandles(ctx, ids)
	if err != nil {
		return nil, rankings.ErrUnavailable
	}
	for id, handle := range handles {
		if !requested[id] || handle == "" {
			return nil, rankings.ErrUnavailable
		}
	}
	return handles, nil
}
