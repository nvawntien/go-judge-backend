package rankings

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

type scores []Score

func (s scores) Scores(context.Context, Metric) ([]Score, error) {
	return append([]Score(nil), s...), nil
}

type directory func([]string) (map[string]string, error)

func (d directory) Visible(_ context.Context, ids []string) (map[string]string, error) { return d(ids) }
func TestBoard(t *testing.T) {
	var values scores
	names := map[string]string{}
	for i := 0; i < 24; i++ {
		id := fmt.Sprintf("11111111-1111-4111-8111-%012d", i)
		points := int64(100 - i)
		if i == 21 {
			points = 80
		}
		values = append(values, Score{id, points})
		if i != 0 {
			names[id] = fmt.Sprintf("learner%02d", i)
		}
	}
	calls := 0
	b := Board{values, directory(func(ids []string) (map[string]string, error) {
		calls++
		if len(ids) != 24 {
			t.Fatal(len(ids))
		}
		return names, nil
	})}
	ctx := context.Background()
	page, err := b.Read(ctx, XP, 1, values[22].ID)
	if err != nil || calls != 1 || page.Total != 23 || len(page.Items) != 20 || page.Mine == nil || page.Mine.Rank != 22 || page.Items[19].Rank != 20 || page.Items[19].Username != "learner20" {
		t.Fatal(page, err)
	}
	page, err = b.Read(ctx, XP, 2, values[0].ID)
	if err != nil || page.Mine != nil || len(page.Items) != 3 || page.Items[0].Username != "learner21" || page.Items[0].Rank != 20 || page.Items[1].Rank != 22 {
		t.Fatal(page, err)
	}
	page, err = b.Read(ctx, XP, 3, "")
	if err != nil || page.Mine != nil || page.Items == nil || len(page.Items) != 0 {
		t.Fatal(page, err)
	}
	b.Source = scores{}
	page, err = b.Read(ctx, Solved, 1, "")
	if err != nil || calls != 3 || page.Items == nil || page.Total != 0 {
		t.Fatal(page, err, calls)
	}
}
func TestBoardFailsClosed(t *testing.T) {
	s := Score{"11111111-1111-4111-8111-111111111111", 10}
	for _, b := range []Board{
		{scores{s, s}, directory(nil)},
		{make(scores, MaxCandidates+1), directory(nil)},
		{scores{s}, directory(func([]string) (map[string]string, error) {
			return map[string]string{s.ID: "private"}, errors.New("offline")
		})},
		{scores{s}, directory(func([]string) (map[string]string, error) { return map[string]string{"unknown": "private"}, nil })},
	} {
		p, err := b.Read(context.Background(), XP, 1, "")
		if err == nil || p.Items != nil {
			t.Fatal(p, err)
		}
	}
}
