package user

import (
	"context"
	"testing"

	"go-judge-system/pkg/rankings"
)

type directoryLookup func([]string) (map[string]string, error)

func (l directoryLookup) PublicHandles(_ context.Context, ids []string) (map[string]string, error) {
	return l(ids)
}
func TestRankingCandidates(t *testing.T) {
	const a = "11111111-1111-4111-8111-111111111111"
	const b = "22222222-2222-4222-8222-222222222222"
	calls := 0
	d := RankingDirectory{Accounts: directoryLookup(func(ids []string) (map[string]string, error) {
		calls++
		return map[string]string{a: "visible"}, nil
	})}
	for _, bad := range [][]string{nil, {a, a}, {b, "bad"}, make([]string, rankings.MaxCandidates+1)} {
		if _, err := d.Visible(context.Background(), bad); err != ErrCandidates {
			t.Fatal("invalid candidates read")
		}
	}
	if calls != 0 {
		t.Fatal("queried invalid IDs")
	}
	got, err := d.Visible(context.Background(), []string{b, a})
	if err != nil || len(got) != 1 || got[a] != "visible" || calls != 1 {
		t.Fatal("unexpected directory result")
	}
	if got, err := d.Visible(context.Background(), []string{b}); err == nil || len(got) > 0 {
		t.Fatal("unrequested identity disclosed")
	}
}
