package user

import (
	"context"
	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/submission/internal/application/dto"
	"go-judge-system/services/submission/internal/application/port/outbound"
	"go-judge-system/services/submission/internal/domain"
	"testing"
	"time"
)

type rankingFixture struct {
	outbound.ProblemReader
	checked        bool
	reads, batches int
}

func (f *rankingFixture) GetProblem(_ context.Context, id int64, actor dto.ProblemActor) (dto.ProblemMetadata, error) {
	return dto.ProblemMetadata{ID: id, Track: contenttrack.BeyondLeetcode, PremiumAccessChecked: f.checked}, nil
}
func (f *rankingFixture) ReadBoard(_ context.Context, _ dto.BoardQuery, user string, track contenttrack.Track) ([]outbound.RankedResult, *dto.Comparison, error) {
	f.reads++
	if user != "viewer" || track != contenttrack.BeyondLeetcode {
		panic("wrong cohort")
	}
	return []outbound.RankedResult{{UserID: "1", Username: "one"}, {UserID: "2", Username: "two"}, {UserID: "3", Username: "three"}}, nil, nil
}
func (f *rankingFixture) ResolveHandles(_ context.Context, names []string) (map[string]string, error) {
	f.batches++
	if len(names) != 3 {
		panic("unexpected batch")
	}
	return map[string]string{"one": "1", "two": "different"}, nil
}
func TestBoardPrivacyAndEntitlement(t *testing.T) {
	ctx := context.Background()
	f := &rankingFixture{}
	u := NewLeaderboard(f, f, f).(*leaderboard)
	q := dto.BoardQuery{ProblemID: 1, Language: "GO"}
	actor := auth.Claims{UserID: "viewer", Role: rbac.RoleUser}
	if _, err := u.Execute(ctx, auth.Claims{}, q); err != domain.ErrSubmissionUnauthenticated {
		t.Fatal(err)
	}
	f.checked = true
	if _, err := u.Execute(ctx, actor, q); err != domain.ErrProblemNotFound {
		t.Fatal(err)
	}
	actor.PremiumUntil = time.Now().Add(time.Hour)
	f.checked = false
	if _, err := u.Execute(ctx, actor, q); err != domain.ErrProblemNotFound || f.reads != 0 {
		t.Fatal(err, f.reads)
	}
	f.checked = true
	out, err := u.Execute(ctx, actor, q)
	if err != nil || len(out.Items) != 3 || out.Items[0].Username != "one" || out.Items[1].Username != "" || out.Items[2].Username != "" || f.batches != 1 {
		t.Fatal(out, err)
	}
	clock := time.Now()
	u.now = func() time.Time { n := clock; clock = actor.PremiumUntil; return n }
	if _, err := u.Execute(ctx, actor, q); err != domain.ErrProblemNotFound {
		t.Fatal(err)
	}
	u.now = time.Now
	id := int64(7)
	q.SubmissionID = &id
	if _, err := u.Execute(ctx, actor, q); err != domain.ErrSubmissionNotFound || f.batches != 2 {
		t.Fatal(err, f.batches)
	}
}
