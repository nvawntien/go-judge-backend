package practicehistory

import (
	"context"
	pb "go-judge-system/pkg/pb/learning/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"testing"
)

func TestSolvedTagsCannotMixCatalogModes(t *testing.T) {
	calls := 0
	c := catalog{tags: func(_ context.Context, ids []int64, paid bool) ([]SolvedTag, error) {
		calls++
		if len(ids) != 2 || !paid {
			t.Fatal("wrong request")
		}
		return []SolvedTag{{Name: "Math", Slug: "math", Solved: 2}}, nil
	}}
	for _, r := range []*pb.Reference{
		{Kind: "solved-tags"}, {Kind: "solved-tags", SolvedIds: []int64{0}},
		{Kind: "solved-tags", SolvedIds: []int64{1, 1}},
		{Kind: "solved-tags", SolvedIds: make([]int64, 10001)},
		{Kind: "solved-tags", SolvedIds: []int64{1}, Id: "1"},
		{Kind: "problem", Id: "1", IncludePremium: true},
		{Kind: "contest-problem", ContestId: "c", SolvedIds: []int64{2}},
	} {
		if _, err := c.Check(context.Background(), r); status.Code(err) != codes.InvalidArgument {
			t.Fatal(err)
		}
	}
	result, err := c.Check(context.Background(), &pb.Reference{Kind: "solved-tags", SolvedIds: []int64{5, 7}, IncludePremium: true})
	if err != nil || calls != 1 || result.Available || !result.TagsComplete || len(result.Tags) != 1 || result.Tags[0].Solved != 2 {
		t.Fatal(result, err)
	}
}
