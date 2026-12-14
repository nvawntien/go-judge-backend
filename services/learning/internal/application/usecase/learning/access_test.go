package learning

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/domain"
)

func assertSafe(t *testing.T, value any) {
	t.Helper()
	b, err := json.Marshal(value)
	must(t, err)
	if strings.Contains(string(b), "PRIVATE_") {
		t.Fatalf("private sections leaked: %s", b)
	}
}
func TestLearningReadAccessMatrix(t *testing.T) {
	for _, track := range []contenttrack.Track{contenttrack.DSA, contenttrack.BeyondLeetcode} {
		for _, tc := range []struct {
			name    string
			a       domain.Actor
			premium bool
			denied  bool
		}{
			{name: "guest"},
			{name: "guest forged expiry", a: domain.Actor{PremiumUntil: testNow.Add(time.Hour)}},
			{name: "free user", a: learner},
			{name: "premium before expiry", a: domain.Actor{UserID: "alice", Role: rbac.RoleUser, PremiumUntil: testNow.Add(time.Nanosecond)}, premium: true},
			{name: "at exact expiry", a: domain.Actor{UserID: "alice", Role: rbac.RoleUser, PremiumUntil: testNow}},
			{name: "after expiry", a: domain.Actor{UserID: "alice", Role: rbac.RoleUser, PremiumUntil: testNow.Add(-time.Nanosecond)}},
			{name: "moderator", a: staff, premium: true},
			{name: "admin", a: domain.Actor{UserID: "admin", Role: rbac.RoleAdmin}, premium: true},
			{name: "invalid role", a: domain.Actor{UserID: "alice", Role: "contributor", PremiumUntil: testNow.Add(time.Hour)}, denied: true},
			{name: "missing identity", a: domain.Actor{Role: rbac.RoleAdmin}, denied: true},
			{name: "missing role", a: domain.Actor{UserID: "alice"}, denied: true},
		} {
			t.Run(string(track)+"/"+tc.name, func(t *testing.T) {
				d := definition()
				d.Track = track
				s, _ := setup(t, d)
				full := track == contenttrack.DSA || tc.premium
				v, err := s.Read(ctx, tc.a, d.ID, clockAt(testNow))
				if tc.denied {
					wantErr(t, err, domain.ErrForbidden)
					if !reflect.DeepEqual(v, dto.RoadmapView{}) {
						t.Fatal("denied read returned data")
					}
					_, err = s.ReadNode(ctx, tc.a, d.ID, "a", clockAt(testNow))
					wantErr(t, err, domain.ErrForbidden)
					_, err = s.Continue(ctx, tc.a, clockAt(testNow))
					wantErr(t, err, domain.ErrForbidden)
					return
				}
				must(t, err)
				wantAccess := contenttrack.Teaser
				if full {
					wantAccess = contenttrack.Full
				}
				if v.Access != wantAccess || v.Nodes[0].Locked == full || !v.Nodes[1].Locked || v.Nodes[1].Content != nil || v.Next == nil || v.Next.ID != "a" {
					t.Fatalf("wrong projection: %+v", v)
				}
				assertSafe(t, v.Next)
				assertSafe(t, v.Nodes[1])
				n, err := s.ReadNode(ctx, tc.a, d.ID, "a", clockAt(testNow))
				must(t, err)
				if full {
					if n.Content == nil || n.Content.Reading != "PRIVATE_READING_A" || len(n.Content.Practice) != 2 || len(n.Content.Resources) != 1 {
						t.Fatal("missing full content")
					}
				} else {
					assertSafe(t, v)
					assertSafe(t, n)
					if n.Content != nil {
						t.Fatal("teaser has content")
					}
				}
				locked, err := s.ReadNode(ctx, tc.a, d.ID, "b", clockAt(testNow))
				must(t, err)
				assertSafe(t, locked)
				if tc.a.SignedIn() {
					must(t, s.Follow(ctx, tc.a, d.ID, true, clockAt(testNow)))
					continued, err := s.Continue(ctx, tc.a, clockAt(testNow))
					must(t, err)
					if len(continued) != 1 || continued[0].Access != wantAccess {
						t.Fatalf("continue access %+v", continued)
					}
					assertSafe(t, continued[0].Nodes[1])
					if !full {
						assertSafe(t, continued)
					}
					markErr := s.MarkReading(ctx, tc.a, d.ID, "a", clockAt(testNow))
					if full {
						must(t, markErr)
						wantErr(t, s.MarkReading(ctx, tc.a, d.ID, "b", clockAt(testNow)), domain.ErrLocked)
					} else {
						wantErr(t, markErr, domain.ErrForbidden)
					}
				} else {
					wantErr(t, s.MarkReading(ctx, tc.a, d.ID, "a", clockAt(testNow)), domain.ErrForbidden)
					wantErr(t, s.Follow(ctx, tc.a, d.ID, true, clockAt(testNow)), domain.ErrForbidden)
				}
			})
		}
	}
}
func TestExactExpiryRechecksAllReadAndMutationPaths(t *testing.T) {
	d := definition()
	d.Track = contenttrack.BeyondLeetcode
	s, store := setup(t, d)
	a := domain.Actor{UserID: "alice", Role: rbac.RoleUser, PremiumUntil: testNow.Add(time.Second)}
	must(t, s.Follow(ctx, a, d.ID, true, clockAt(testNow)))
	before := get(t, s, a, d.ID, testNow)
	if before.Nodes[0].Content == nil {
		t.Fatal("not full before expiry")
	}
	for _, now := range []time.Time{a.PremiumUntil, a.PremiumUntil.Add(time.Nanosecond)} {
		v := get(t, s, a, d.ID, now)
		assertSafe(t, v)
		if v.Access != contenttrack.Teaser {
			t.Fatal("expiry not exact")
		}
		n, err := s.ReadNode(ctx, a, d.ID, "a", clockAt(now))
		must(t, err)
		assertSafe(t, n)
		list, err := s.Continue(ctx, a, clockAt(now))
		must(t, err)
		assertSafe(t, list)
		wantErr(t, s.MarkReading(ctx, a, d.ID, "a", clockAt(now)), domain.ErrForbidden)
	}
	if store.state.progress[progressKey{a.UserID, d.ID}].ReadingDone["a"] {
		t.Fatal("expired reading mark persisted")
	}
}
func TestUnsupportedStoredTrackAndUnpublishedFailClosed(t *testing.T) {
	for _, track := range []contenttrack.Track{"", "unknown", "system-design"} {
		s, store := setup(t, definition())
		r := store.state.roadmaps["roadmap"]
		r.Track = track
		store.state.roadmaps[r.ID] = r
		for _, a := range []domain.Actor{{}, learner, staff, {UserID: "admin", Role: rbac.RoleAdmin}} {
			_, err := s.Read(ctx, a, r.ID, clockAt(testNow))
			wantErr(t, err, domain.ErrNotFound)
			_, err = s.ReadNode(ctx, a, r.ID, "a", clockAt(testNow))
			wantErr(t, err, domain.ErrNotFound)
			if a.SignedIn() {
				store.state.progress[progressKey{a.UserID, r.ID}] = domain.Progress{Followed: true}
				list, err := s.Continue(ctx, a, clockAt(testNow))
				must(t, err)
				if len(list) != 0 {
					t.Fatal("unsupported track in continue")
				}
				wantErr(t, s.MarkReading(ctx, a, r.ID, "a", clockAt(testNow)), domain.ErrNotFound)
			}
		}
	}
}
func TestIneligibleNodeCannotBypassPrerequisites(t *testing.T) {
	d := definition()
	d.Nodes = append(d.Nodes, d.Nodes[1])
	d.Nodes[2].ID = "c"
	d.Nodes[2].Prerequisites = []string{"a", "b"}
	s, store := setup(t, d)
	wantErr(t, s.MarkReading(ctx, learner, d.ID, "b", clockAt(testNow)), domain.ErrLocked)
	wantErr(t, s.MarkReading(ctx, learner, d.ID, "c", clockAt(testNow)), domain.ErrLocked)
	if len(store.state.progress) != 0 {
		t.Fatal("locked mark persisted")
	}
	must(t, s.MarkReading(ctx, learner, d.ID, "a", clockAt(testNow)))
	facts := NewPracticeProjection(store)
	must(t, facts.ApplySolved(ctx, learner.UserID, d.Nodes[0].Practice[0]))
	must(t, facts.ApplySolved(ctx, learner.UserID, d.Nodes[0].Practice[1]))
	n, err := s.ReadNode(ctx, learner, d.ID, "c", clockAt(testNow))
	must(t, err)
	assertSafe(t, n)
	wantErr(t, s.MarkReading(ctx, learner, d.ID, "c", clockAt(testNow)), domain.ErrLocked)
	must(t, s.MarkReading(ctx, learner, d.ID, "b", clockAt(testNow)))
	n, err = s.ReadNode(ctx, learner, d.ID, "c", clockAt(testNow))
	must(t, err)
	if n.Content == nil || n.Locked {
		t.Fatal("eligible node still locked")
	}
	wantErr(t, s.MarkReading(ctx, learner, d.ID, "missing", clockAt(testNow)), domain.ErrNotFound)
	_, err = s.ReadNode(ctx, learner, d.ID, "missing", clockAt(testNow))
	wantErr(t, err, domain.ErrNotFound)
}
func TestReadProjectionsCannotMutateStoredDefinition(t *testing.T) {
	s, _ := setup(t, definition())
	v := get(t, s, learner, "roadmap", testNow)
	v.Nodes[0].Content.Practice[0].ID = "other"
	v.Nodes[0].Content.Resources[0].URL = "other"
	v.Nodes[1].Prerequisites[0] = "other"
	v.Next.Title = "other"
	original := get(t, s, learner, "roadmap", testNow)
	if original.Nodes[0].Content.Practice[0].ID != "PRIVATE_PROBLEM" || original.Nodes[1].Prerequisites[0] != "a" || original.Next.Title != "A" {
		t.Fatal("projection aliases repository state")
	}
}

func TestUnpublishedNeverAppearsForAnyRoleOrTrack(t *testing.T) {
	for _, track := range []contenttrack.Track{contenttrack.DSA, contenttrack.BeyondLeetcode} {
		for _, a := range []domain.Actor{learner, staff, {UserID: "admin", Role: rbac.RoleAdmin}, {UserID: "premium", Role: rbac.RoleUser, PremiumUntil: testNow.Add(time.Hour)}} {
			d := definition()
			d.Track = track
			s, _ := setup(t, d)
			must(t, s.Follow(ctx, a, d.ID, true, clockAt(testNow)))
			d.Published = false
			must(t, s.Update(ctx, staff, d))
			v, err := s.Read(ctx, a, d.ID, clockAt(testNow))
			wantErr(t, err, domain.ErrNotFound)
			assertSafe(t, v)
			n, err := s.ReadNode(ctx, a, d.ID, "a", clockAt(testNow))
			wantErr(t, err, domain.ErrNotFound)
			assertSafe(t, n)
			list, err := s.Continue(ctx, a, clockAt(testNow))
			must(t, err)
			if len(list) != 0 {
				t.Fatal("unpublished roadmap in continue")
			}
			wantErr(t, s.MarkReading(ctx, a, d.ID, "a", clockAt(testNow)), domain.ErrNotFound)
			must(t, s.Follow(ctx, a, d.ID, false, clockAt(testNow)))
		}
	}
}
func TestCorruptStoredDefinitionNeverLeaksPartialContent(t *testing.T) {
	s, store := setup(t, definition())
	must(t, s.Follow(ctx, learner, "roadmap", true, clockAt(testNow)))
	r := store.state.roadmaps["roadmap"]
	r.Nodes[0].Prerequisites = []string{"missing"}
	store.state.roadmaps[r.ID] = r
	v, err := s.Read(ctx, learner, r.ID, clockAt(testNow))
	wantErr(t, err, domain.ErrInvalid)
	assertSafe(t, v)
	n, err := s.ReadNode(ctx, learner, r.ID, "a", clockAt(testNow))
	wantErr(t, err, domain.ErrInvalid)
	assertSafe(t, n)
	list, err := s.Continue(ctx, learner, clockAt(testNow))
	wantErr(t, err, domain.ErrInvalid)
	if list != nil {
		t.Fatal("corrupt content yielded partial continue")
	}
	wantErr(t, s.MarkReading(ctx, learner, r.ID, "a", clockAt(testNow)), domain.ErrInvalid)
}
