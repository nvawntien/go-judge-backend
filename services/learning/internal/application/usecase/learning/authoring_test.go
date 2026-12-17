package learning

import (
	"context"
	"reflect"
	"testing"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/domain"
)

func TestStaffAuthoringOwnershipAndPublication(t *testing.T) {
	for _, a := range []domain.Actor{{}, learner, {UserID: "bad", Role: "contributor"}, {Role: rbac.RoleAdmin}} {
		wantErr(t, NewService(newStore()).Create(ctx, a, definition()), domain.ErrForbidden)
	}
	s, store := setup(t, definition())
	if store.state.roadmaps["roadmap"].OwnerID != staff.UserID {
		t.Fatal("owner not assigned from actor")
	}
	wantErr(t, s.Create(ctx, staff, definition()), domain.ErrConflict)
	other := domain.Actor{UserID: "other-staff", Role: rbac.RoleModerator}
	d := definition()
	d.Title = "Changed"
	wantErr(t, s.Update(ctx, learner, d), domain.ErrForbidden)
	wantErr(t, s.Update(ctx, other, d), domain.ErrForbidden)
	if get(t, s, learner, d.ID, testNow).Title != "Roadmap" {
		t.Fatal("denied mutation persisted")
	}
	must(t, s.Update(ctx, staff, d))
	admin := domain.Actor{UserID: "admin", Role: rbac.RoleAdmin}
	d.Published = false
	must(t, s.Update(ctx, admin, d))
	if store.state.roadmaps[d.ID].OwnerID != staff.UserID {
		t.Fatal("update changed ownership")
	}
	for _, a := range []domain.Actor{{}, learner, staff, admin} {
		v, err := s.Read(ctx, a, d.ID, clockAt(testNow))
		wantErr(t, err, domain.ErrNotFound)
		if !reflect.DeepEqual(v, dto.RoadmapView{}) {
			t.Fatal("unpublished content leaked")
		}
		_, err = s.ReadNode(ctx, a, d.ID, "a", clockAt(testNow))
		wantErr(t, err, domain.ErrNotFound)
	}
	wantErr(t, s.Follow(ctx, staff, d.ID, true, clockAt(testNow)), domain.ErrNotFound)
	wantErr(t, s.MarkReading(ctx, admin, d.ID, "a", clockAt(testNow)), domain.ErrNotFound)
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
	wantErr(t, s.Update(ctx, staff, d), domain.ErrConflict)
	d = definition()
	d.ID = "missing"
	wantErr(t, s.Update(ctx, staff, d), domain.ErrNotFound)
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

type practiceLookup struct {
	calls     int
	available bool
	err       error
}

func (p *practiceLookup) Available(context.Context, domain.Item, contenttrack.Track) (bool, error) {
	p.calls++
	return p.available, p.err
}
func TestInteractiveAuthoringRequiresOwnerConfirmation(t *testing.T) {
	store := newStore()
	lookup := &practiceLookup{}
	service, err := NewInteractiveService(store, lookup)
	must(t, err)
	d := definition()
	wantErr(t, service.Create(ctx, staff, d), domain.ErrInvalid)
	if len(store.state.roadmaps) != 0 {
		t.Fatal("unavailable practice saved")
	}
	lookup.available = true
	must(t, service.Create(ctx, staff, d))
	calls := lookup.calls
	d.Title = "Changed"
	wantErr(t, service.Update(ctx, domain.Actor{UserID: "other-staff", Role: rbac.RoleModerator}, d), domain.ErrForbidden)
	if lookup.calls != calls {
		t.Fatal("unauthorized lookup")
	}
	lookup.err = context.DeadlineExceeded
	wantErr(t, service.Update(ctx, staff, d), context.DeadlineExceeded)
	if store.state.roadmaps[d.ID].Title == d.Title {
		t.Fatal("failed owner lookup changed definition")
	}
}
