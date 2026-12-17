package user

import (
	"context"
	"go-judge-system/pkg/rankings"
	"time"
)

type FollowerReader interface {
	ActiveFollowers(context.Context, string, time.Time, int) ([]string, error)
}
type Audience struct{ Reader FollowerReader }

func (a Audience) Resolve(ctx context.Context, id string, at time.Time) ([]string, error) {
	if !rankings.ValidID(id) || at.UnixMicro() <= 0 || at.After(time.Now().Add(5*time.Second)) {
		return nil, ErrCandidates
	}
	if a.Reader == nil {
		return nil, rankings.ErrUnavailable
	}
	ids, err := a.Reader.ActiveFollowers(ctx, id, at, 1001)
	if err != nil || len(ids) > 1000 {
		return nil, rankings.ErrUnavailable
	}
	seen := make(map[string]bool, len(ids))
	for _, user := range ids {
		if !rankings.ValidID(user) || user == id || seen[user] {
			return nil, rankings.ErrUnavailable
		}
		seen[user] = true
	}
	return ids, nil
}
