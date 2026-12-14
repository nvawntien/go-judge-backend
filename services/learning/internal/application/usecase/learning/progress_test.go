package learning

import (
	"reflect"
	"sync"
	"testing"

	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/domain"
)

func TestTrustedPracticeReadingAndPerUserIsolation(t *testing.T) {
	s, store := setup(t, definition())
	projection := NewPracticeProjection(store)
	bob := domain.Actor{UserID: "bob", Role: rbac.RoleUser}
	must(t, s.MarkReading(ctx, learner, "roadmap", "a", clockAt(testNow)))
	problem := domain.Item{Kind: domain.Problem, ID: "PRIVATE_PROBLEM"}
	quiz := domain.Item{Kind: domain.Quiz, ID: "PRIVATE_QUIZ"}
	for range 3 {
		must(t, projection.ApplySolved(ctx, learner.UserID, problem))
	}
	a := get(t, s, learner, "roadmap", testNow)
	if a.Nodes[0].Complete || a.Nodes[0].SolvedPractice != 1 || a.Next.ID != "a" {
		t.Fatalf("partial: %+v", a)
	}
	must(t, projection.ApplySolved(ctx, bob.UserID, quiz))
	if get(t, s, learner, "roadmap", testNow).Nodes[0].Complete {
		t.Fatal("bob completed alice node")
	}
	must(t, projection.ApplySolved(ctx, learner.UserID, quiz))
	a = get(t, s, learner, "roadmap", testNow)
	if a.Completed != 1 || a.Next.ID != "b" || a.Nodes[1].SolvedPractice != 1 || a.Nodes[1].Content == nil {
		t.Fatalf("reuse failed: %+v", a)
	}
	for range 3 {
		must(t, s.MarkReading(ctx, learner, "roadmap", "b", clockAt(testNow)))
	}
	a = get(t, s, learner, "roadmap", testNow)
	if a.Completed != 2 || a.Next != nil {
		t.Fatalf("finish: %+v", a)
	}
	b := get(t, s, bob, "roadmap", testNow)
	if b.Completed != 0 || b.Nodes[0].ReadingDone || b.Nodes[0].SolvedPractice != 1 || b.Nodes[1].SolvedPractice != 0 || b.Next.ID != "a" {
		t.Fatalf("isolation: %+v", b)
	}
	d := definition()
	d.ID = "second"
	must(t, s.Create(ctx, staff, d))
	second := get(t, s, learner, d.ID, testNow)
	if second.Completed != 0 || second.Nodes[0].SolvedPractice != 2 {
		t.Fatal("facts should span roadmaps but reading marks must not")
	}
	// Consumer facts may arrive before a roadmap or follow exists.
	must(t, projection.ApplySolved(ctx, "future-user", problem))
	if get(t, s, domain.Actor{UserID: "future-user", Role: rbac.RoleUser}, d.ID, testNow).Nodes[0].SolvedPractice != 1 {
		t.Fatal("early fact lost")
	}
	for _, tc := range []struct {
		user string
		item domain.Item
	}{{"", problem}, {" ", problem}, {"alice", domain.Item{Kind: domain.Quiz}}, {"alice", domain.Item{Kind: "reading", ID: "a"}}} {
		wantErr(t, projection.ApplySolved(ctx, tc.user, tc.item), domain.ErrInvalid)
	}
}
func TestFollowContinuePersonalDeterministicAndHidden(t *testing.T) {
	s, _ := setup(t, definition())
	bob := domain.Actor{UserID: "bob", Role: rbac.RoleUser}
	for _, id := range []string{"z", "a", "b"} {
		d := definition()
		d.ID = id
		d.Nodes[0].Practice = nil
		d.Nodes = d.Nodes[:1]
		must(t, s.Create(ctx, staff, d))
		for range 2 {
			must(t, s.Follow(ctx, learner, id, true, clockAt(testNow)))
		}
	}
	must(t, s.Follow(ctx, bob, "roadmap", true, clockAt(testNow)))
	for range 10 {
		list, err := s.Continue(ctx, learner, clockAt(testNow))
		must(t, err)
		ids := []string{}
		for _, v := range list {
			ids = append(ids, v.ID)
		}
		if !reflect.DeepEqual(ids, []string{"a", "b", "z"}) {
			t.Fatalf("order %v", ids)
		}
	}
	list, err := s.Continue(ctx, bob, clockAt(testNow))
	must(t, err)
	if len(list) != 1 || list[0].ID != "roadmap" {
		t.Fatal("follows leaked across users")
	}
	must(t, s.MarkReading(ctx, learner, "a", "a", clockAt(testNow)))
	list, err = s.Continue(ctx, learner, clockAt(testNow))
	must(t, err)
	if list[0].Next != nil || list[0].Completed != 1 {
		t.Fatal("completed continue still recommends")
	}
	d := definition()
	d.ID = "b"
	d.Published = false
	must(t, s.Update(ctx, staff, d))
	list, err = s.Continue(ctx, learner, clockAt(testNow))
	must(t, err)
	if len(list) != 2 {
		t.Fatal("hidden follow returned")
	}
	for _, v := range list {
		if v.ID == "b" {
			t.Fatal("hidden roadmap leaked")
		}
	}
	for range 2 {
		must(t, s.Follow(ctx, learner, "b", false, clockAt(testNow)))
		must(t, s.Follow(ctx, learner, "z", false, clockAt(testNow)))
	}
	list, err = s.Continue(ctx, learner, clockAt(testNow))
	must(t, err)
	if len(list) != 1 || list[0].ID != "a" {
		t.Fatal("unfollow failed")
	}
	wantErr(t, s.Follow(ctx, learner, "missing", true, clockAt(testNow)), domain.ErrNotFound)
	for _, a := range []domain.Actor{{}, {UserID: "x", Role: "unknown"}} {
		wantErr(t, s.Follow(ctx, a, "a", false, clockAt(testNow)), domain.ErrForbidden)
		_, err = s.Continue(ctx, a, clockAt(testNow))
		wantErr(t, err, domain.ErrForbidden)
	}
}
func TestProgressFailuresRollbackAndReturnNoPartialRead(t *testing.T) {
	for _, op := range []string{"progress", "solved", "put-progress", "commit"} {
		t.Run(op, func(t *testing.T) {
			s, store := setup(t, definition())
			store.state.fail = op
			wantErr(t, s.MarkReading(ctx, learner, "roadmap", "a", clockAt(testNow)), errStorage)
			if len(store.state.progress) != 0 {
				t.Fatal("failed reading mark persisted")
			}
			if op != "solved" {
				wantErr(t, s.Follow(ctx, learner, "roadmap", true, clockAt(testNow)), errStorage)
				if len(store.state.progress) != 0 {
					t.Fatal("failed follow persisted")
				}
			}
		})
	}
	for _, op := range []string{"begin", "roadmap", "progress", "solved", "commit"} {
		t.Run("read/"+op, func(t *testing.T) {
			s, store := setup(t, definition())
			must(t, s.Follow(ctx, learner, "roadmap", true, clockAt(testNow)))
			store.state.fail = op
			v, err := s.Read(ctx, learner, "roadmap", clockAt(testNow))
			wantErr(t, err, errStorage)
			if !reflect.DeepEqual(v, dto.RoadmapView{}) {
				t.Fatal("failed read exposed partial content")
			}
			n, err := s.ReadNode(ctx, learner, "roadmap", "a", clockAt(testNow))
			wantErr(t, err, errStorage)
			if !reflect.DeepEqual(n, dto.NodeView{}) {
				t.Fatal("failed node read exposed content")
			}
			list, err := s.Continue(ctx, learner, clockAt(testNow))
			wantErr(t, err, errStorage)
			if list != nil {
				t.Fatal("failed continue exposed partial content")
			}
		})
	}
	s, store := setup(t, definition())
	must(t, s.Follow(ctx, learner, "roadmap", true, clockAt(testNow)))
	store.state.fail = "followed"
	list, err := s.Continue(ctx, learner, clockAt(testNow))
	wantErr(t, err, errStorage)
	if list != nil {
		t.Fatal("failed follows exposed data")
	}
	for _, op := range []string{"mark-solved", "commit"} {
		store.state.fail = op
		wantErr(t, NewPracticeProjection(store).ApplySolved(ctx, learner.UserID, domain.Item{Kind: domain.Quiz, ID: "quiz"}), errStorage)
		if len(store.state.solved[learner.UserID]) != 0 {
			t.Fatal("failed fact persisted")
		}
	}
}
func TestConcurrentIdempotentFactsAndFollows(t *testing.T) {
	s, store := setup(t, definition())
	projection := NewPracticeProjection(store)
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.Follow(ctx, learner, "roadmap", true, clockAt(testNow)); err != nil {
				t.Error(err)
			}
			if err := projection.ApplySolved(ctx, learner.UserID, domain.Item{Kind: domain.Problem, ID: "PRIVATE_PROBLEM"}); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	list, err := s.Continue(ctx, learner, clockAt(testNow))
	must(t, err)
	if len(list) != 1 || list[0].Nodes[0].SolvedPractice != 1 {
		t.Fatal("concurrent duplicate effects")
	}
}
