package application

import (
	"reflect"
	"testing"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/domain"
)

func TestStaffAuthoringOwnershipAndPublication(t *testing.T) {
	for _, a := range []Actor{{}, learner, {UserID: "bad", Role: "contributor"}, {Role: rbac.RoleAdmin}} {
		wantErr(t, New(newStore()).Create(ctx, a, definition()), ErrForbidden)
	}
	s, store := setup(t, definition())
	if store.state.roadmaps["roadmap"].OwnerID != staff.UserID {
		t.Fatal("owner not assigned from actor")
	}
	wantErr(t, s.Create(ctx, staff, definition()), ErrConflict)
	other := Actor{UserID: "other-staff", Role: rbac.RoleModerator}
	d := definition()
	d.Title = "Changed"
	wantErr(t, s.Update(ctx, learner, d), ErrForbidden)
	wantErr(t, s.Update(ctx, other, d), ErrForbidden)
	if get(t, s, learner, d.ID, testNow).Title != "Roadmap" {
		t.Fatal("denied mutation persisted")
	}
	must(t, s.Update(ctx, staff, d))
	admin := Actor{UserID: "admin", Role: rbac.RoleAdmin}
	d.Published = false
	must(t, s.Update(ctx, admin, d))
	if store.state.roadmaps[d.ID].OwnerID != staff.UserID {
		t.Fatal("update changed ownership")
	}
	for _, a := range []Actor{{}, learner, staff, admin} {
		v, err := s.Read(ctx, a, d.ID, clockAt(testNow))
		wantErr(t, err, ErrNotFound)
		if !reflect.DeepEqual(v, RoadmapView{}) {
			t.Fatal("unpublished content leaked")
		}
		_, err = s.ReadNode(ctx, a, d.ID, "a", clockAt(testNow))
		wantErr(t, err, ErrNotFound)
	}
	wantErr(t, s.Follow(ctx, staff, d.ID, true, clockAt(testNow)), ErrNotFound)
	wantErr(t, s.MarkReading(ctx, admin, d.ID, "a", clockAt(testNow)), ErrNotFound)
}
func TestAuthoringInvalidCandidateIsAtomic(t *testing.T) {
	s, store := setup(t, definition())
	before := store.state.roadmaps["roadmap"].Clone()
	d := definition()
	d.Title = "Should not persist"
	d.Nodes[0].Prerequisites = []string{"b"}
	wantErr(t, s.Update(ctx, staff, d), domain.ErrInvalid)
	if !reflect.DeepEqual(before, store.state.roadmaps["roadmap"]) {
		t.Fatal("invalid mutation persisted")
	}
	for _, track := range []contenttrack.Track{"", "system-design", "DSA"} {
		d = definition()
		d.ID = "new"
		d.Track = track
		wantErr(t, s.Create(ctx, staff, d), domain.ErrInvalid)
	}
	d = definition()
	d.Track = contenttrack.BeyondLeetcode
	wantErr(t, s.Update(ctx, staff, d), ErrConflict)
	d = definition()
	d.ID = "missing"
	wantErr(t, s.Update(ctx, staff, d), ErrNotFound)
	d = definition()
	must(t, s.Update(ctx, staff, d))
	d.Nodes[0].Reading = "mutated externally"
	if store.state.roadmaps["roadmap"].Nodes[0].Reading != "PRIVATE_READING_A" {
		t.Fatal("input aliases persisted state")
	}
}
func TestAuthoringStorageFailureRollsBack(t *testing.T) {
	for _, op := range []string{"begin", "roadmap", "put-roadmap", "commit"} {
		t.Run(op, func(t *testing.T) {
			s, store := setup(t, definition())
			before := store.state.roadmaps["roadmap"].Clone()
			store.state.fail = op
			d := definition()
			d.Title = "uncommitted"
			wantErr(t, s.Update(ctx, staff, d), errStorage)
			if !reflect.DeepEqual(before, store.state.roadmaps["roadmap"]) {
				t.Fatal("write not rolled back")
			}
			d.ID = "new"
			wantErr(t, s.Create(ctx, staff, d), errStorage)
			if _, ok := store.state.roadmaps["new"]; ok {
				t.Fatal("create not rolled back")
			}
		})
	}
}
