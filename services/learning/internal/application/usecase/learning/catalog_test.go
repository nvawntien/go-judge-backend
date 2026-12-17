package learning

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

func catalogDefinition(id string, track contenttrack.Track, published bool) dto.Definition {
	d := definition()
	d.ID = id
	d.Title = "Title " + id
	d.Track = track
	d.Published = published
	return d
}
func catalogIDs(page dto.CatalogPage) []string {
	ids := make([]string, len(page.Items))
	for i, item := range page.Items {
		ids[i] = item.ID
	}
	return ids
}
func assertCatalogSafe(t *testing.T, page dto.CatalogPage) {
	t.Helper()
	assertSafe(t, page)
	data, err := json.Marshal(page)
	must(t, err)
	for _, forbidden := range []string{`"Content"`, `"Reading"`, `"Practice"`, `"Resources"`, `"OwnerID"`, `"Published"`} {
		if strings.Contains(string(data), forbidden) {
			t.Fatalf("catalog exposed private field %s: %s", forbidden, data)
		}
	}
}

func TestCatalogPaginationPublicationAndTrackFilter(t *testing.T) {
	s := NewService(newStore())
	for _, d := range []dto.Definition{
		catalogDefinition("z", contenttrack.DSA, true),
		catalogDefinition("b", contenttrack.BeyondLeetcode, true),
		catalogDefinition("a-hidden", contenttrack.DSA, false),
		catalogDefinition("A", contenttrack.DSA, true),
		catalogDefinition("c-hidden", contenttrack.BeyondLeetcode, false),
		catalogDefinition("a", contenttrack.DSA, true),
	} {
		must(t, s.Create(ctx, staff, d))
	}
	for _, tc := range []struct {
		track contenttrack.Track
		ids   []string
	}{
		{"", []string{"A", "a", "b", "z"}},
		{contenttrack.DSA, []string{"A", "a", "z"}},
		{contenttrack.BeyondLeetcode, []string{"b"}},
	} {
		t.Run(string(tc.track), func(t *testing.T) {
			for _, limit := range []int{1, 2, 3, 4, 50} {
				after := ""
				ids := []string{}
				for steps := 0; ; steps++ {
					if steps > len(tc.ids) {
						t.Fatal("cursor did not advance")
					}
					page, err := s.Catalog(ctx, domain.Actor{}, tc.track, after, limit, clockAt(testNow))
					must(t, err)
					assertCatalogSafe(t, page)
					if len(page.Items) > limit {
						t.Fatal("page exceeds limit")
					}
					ids = append(ids, catalogIDs(page)...)
					if page.NextCursor == "" {
						break
					}
					if len(page.Items) != limit || page.NextCursor != page.Items[len(page.Items)-1].ID || page.NextCursor <= after {
						t.Fatalf("invalid cursor page: %+v", page)
					}
					after = page.NextCursor
				}
				if !reflect.DeepEqual(ids, tc.ids) {
					t.Fatalf("limit %d IDs=%v, want %v", limit, ids, tc.ids)
				}
			}
		})
	}
	// Cursor need not identify an existing row; it is an exclusive ordering boundary.
	page, err := s.Catalog(ctx, learner, "", "az", 50, clockAt(testNow))
	must(t, err)
	if !reflect.DeepEqual(catalogIDs(page), []string{"b", "z"}) || page.NextCursor != "" {
		t.Fatalf("boundary page: %+v", page)
	}
	page, err = s.Catalog(ctx, domain.Actor{}, "", "zz", 1, clockAt(testNow))
	must(t, err)
	if len(page.Items) != 0 || page.NextCursor != "" || page.Items == nil {
		t.Fatalf("empty page: %+v", page)
	}
}

// Observe the port call without changing the repository's transactional behavior.
type catalogProbeStore struct {
	base          outbound.LearningRepository
	calls         int
	transactions  int
	rawDefinition *domain.Roadmap
	after         string
	track         contenttrack.Track
	limit         int
}
type catalogProbeTx struct {
	outbound.LearningTx
	probe *catalogProbeStore
}

func (p *catalogProbeStore) Transact(ctx context.Context, fn func(outbound.LearningTx) error) error {
	p.transactions++
	return p.base.Transact(ctx, func(tx outbound.LearningTx) error { return fn(catalogProbeTx{tx, p}) })
}
func (p catalogProbeTx) Roadmap(id string) (domain.Roadmap, error) {
	if p.probe.rawDefinition != nil {
		return *p.probe.rawDefinition, nil
	}
	return p.LearningTx.Roadmap(id)
}
func (p catalogProbeTx) PublishedRoadmaps(after string, track contenttrack.Track, limit int) ([]domain.Roadmap, error) {
	p.probe.calls++
	p.probe.after = after
	p.probe.track = track
	p.probe.limit = limit
	return p.LearningTx.PublishedRoadmaps(after, track, limit)
}

func TestCatalogValidatesBeforeStorageAndBoundsLookahead(t *testing.T) {
	probe := &catalogProbeStore{base: newStore()}
	s := NewService(probe)
	for _, a := range []domain.Actor{{UserID: "alice"}, {Role: rbac.RoleAdmin}, {UserID: " ", Role: rbac.RoleUser}, {UserID: "alice", Role: "unknown"}, {Role: "unknown"}} {
		page, err := s.Catalog(ctx, a, "", "", 1, clockAt(testNow))
		wantErr(t, err, domain.ErrForbidden)
		if !reflect.DeepEqual(page, dto.CatalogPage{}) {
			t.Fatal("invalid actor received data")
		}
	}
	for _, track := range []contenttrack.Track{"DSA", "unknown", "system-design"} {
		_, err := s.Catalog(ctx, learner, track, "", 1, clockAt(testNow))
		wantErr(t, err, domain.ErrInvalid)
	}
	for _, limit := range []int{-1, 0, 51, 1000} {
		_, err := s.Catalog(ctx, learner, "", "", limit, clockAt(testNow))
		wantErr(t, err, domain.ErrInvalid)
	}
	if probe.calls != 0 || probe.transactions != 0 {
		t.Fatal("invalid request reached catalog storage")
	}
	_, err := s.Catalog(ctx, domain.Actor{}, contenttrack.DSA, "after", 50, clockAt(testNow))
	must(t, err)
	if probe.calls != 1 || probe.limit != 51 || probe.track != contenttrack.DSA || probe.after != "after" {
		t.Fatalf("port request: %+v", probe)
	}
}

func TestCatalogAccessExpiryAndGuestIdentityNeverExposeSections(t *testing.T) {
	for _, track := range []contenttrack.Track{contenttrack.DSA, contenttrack.BeyondLeetcode} {
		s, store := setup(t, catalogDefinition("roadmap", track, true))
		store.state.progress[progressKey{learner.UserID, "roadmap"}] = domain.Progress{Followed: true, ReadingDone: map[string]bool{"a": true}}
		store.state.solved[learner.UserID] = map[domain.Item]bool{{Kind: domain.Problem, ID: "PRIVATE_PROBLEM"}: true, {Kind: domain.Quiz, ID: "PRIVATE_QUIZ"}: true}
		for _, tc := range []struct {
			name    string
			a       domain.Actor
			premium bool
		}{
			{"guest", domain.Actor{}, false},
			{"guest expiry alone", domain.Actor{PremiumUntil: testNow.Add(time.Hour)}, false},
			{"free user", learner, false},
			{"premium", domain.Actor{UserID: learner.UserID, Role: rbac.RoleUser, PremiumUntil: testNow.Add(time.Nanosecond)}, true},
			{"exact expiry", domain.Actor{UserID: learner.UserID, Role: rbac.RoleUser, PremiumUntil: testNow}, false},
			{"expired", domain.Actor{UserID: learner.UserID, Role: rbac.RoleUser, PremiumUntil: testNow.Add(-time.Nanosecond)}, false},
			{"moderator", staff, true},
			{"admin", domain.Actor{UserID: "admin", Role: rbac.RoleAdmin}, true},
		} {
			t.Run(string(track)+"/"+tc.name, func(t *testing.T) {
				page, err := s.Catalog(ctx, tc.a, "", "", 50, clockAt(testNow))
				must(t, err)
				assertCatalogSafe(t, page)
				if len(page.Items) != 1 {
					t.Fatalf("catalog: %+v", page)
				}
				item := page.Items[0]
				full := track == contenttrack.DSA || tc.premium
				wantAccess := contenttrack.Teaser
				if full {
					wantAccess = contenttrack.Full
				}
				if item.Access != wantAccess || item.Nodes[0].Locked == full {
					t.Fatalf("access: %+v", item)
				}
				if tc.a.UserID == "" && (item.Completed != 0 || item.Followed || item.Nodes[0].ReadingDone || item.Nodes[0].SolvedPractice != 0) {
					t.Fatal("guest inherited personal progress")
				}
				view := get(t, s, tc.a, "roadmap", testNow)
				if item.ID != view.ID || item.Title != view.Title || item.Track != view.Track || item.Access != view.Access || item.Completed != view.Completed || item.Total != view.Total || item.Followed != view.Followed || !reflect.DeepEqual(item.Next, view.Next) {
					t.Fatal("catalog diverged from roadmap projection")
				}
				for i, node := range item.Nodes {
					if !reflect.DeepEqual(node, view.Nodes[i].NodeSummary) {
						t.Fatal("node summary diverged from roadmap projection")
					}
				}
			})
		}
	}
}

func TestCatalogPersonalProgressIsolationAndDetachedSummaries(t *testing.T) {
	s, store := setup(t, definition())
	projection := NewPracticeProjection(store)
	must(t, s.Follow(ctx, learner, "roadmap", true, clockAt(testNow)))
	must(t, s.MarkReading(ctx, learner, "roadmap", "a", clockAt(testNow)))
	for _, item := range definition().Nodes[0].Practice {
		must(t, projection.ApplySolved(ctx, learner.UserID, item))
	}
	alice, err := s.Catalog(ctx, learner, "", "", 50, clockAt(testNow))
	must(t, err)
	if alice.Items[0].Completed != 1 || !alice.Items[0].Followed || alice.Items[0].Next.ID != "b" || alice.Items[0].Nodes[1].SolvedPractice != 1 {
		t.Fatalf("alice: %+v", alice)
	}
	bob, err := s.Catalog(ctx, domain.Actor{UserID: "bob", Role: rbac.RoleUser}, "", "", 50, clockAt(testNow))
	must(t, err)
	if bob.Items[0].Completed != 0 || bob.Items[0].Followed || bob.Items[0].Next.ID != "a" || bob.Items[0].Nodes[1].SolvedPractice != 0 {
		t.Fatalf("bob: %+v", bob)
	}
	alice.Items[0].Nodes[1].Prerequisites[0] = "changed"
	alice.Items[0].Next.Prerequisites[0] = "changed next"
	again, err := s.Catalog(ctx, learner, "", "", 50, clockAt(testNow))
	must(t, err)
	if again.Items[0].Nodes[1].Prerequisites[0] != "a" || again.Items[0].Next.Prerequisites[0] != "a" || store.state.roadmaps["roadmap"].Nodes[1].Prerequisites[0] != "a" {
		t.Fatal("catalog aliases stored definition")
	}
}

func TestCatalogFailuresReturnNoPartialPage(t *testing.T) {
	for _, failure := range []string{"begin", "catalog", "progress", "solved", "commit"} {
		t.Run(failure, func(t *testing.T) {
			s, store := setup(t, definition())
			must(t, s.Create(ctx, staff, catalogDefinition("a", contenttrack.DSA, true)))
			store.state.fail = failure
			page, err := s.Catalog(ctx, learner, "", "", 1, clockAt(testNow))
			wantErr(t, err, errStorage)
			if !reflect.DeepEqual(page, dto.CatalogPage{}) {
				t.Fatal("failed transaction leaked page/cursor")
			}
		})
	}
	t.Run("corrupt second row", func(t *testing.T) {
		s, store := setup(t, definition())
		must(t, s.Create(ctx, staff, catalogDefinition("a", contenttrack.DSA, true)))
		r := store.state.roadmaps["roadmap"]
		r.Nodes[0].Prerequisites = []string{"missing"}
		store.state.roadmaps[r.ID] = r
		page, err := s.Catalog(ctx, learner, "", "", 50, clockAt(testNow))
		wantErr(t, err, domain.ErrInvalid)
		if !reflect.DeepEqual(page, dto.CatalogPage{}) {
			t.Fatal("corrupt later definition leaked earlier rows")
		}
	})
	t.Run("unsupported stored track", func(t *testing.T) {
		s, store := setup(t, definition())
		r := store.state.roadmaps["roadmap"]
		r.Track = "unknown"
		store.state.roadmaps[r.ID] = r
		page, err := s.Catalog(ctx, staff, "", "", 50, clockAt(testNow))
		wantErr(t, err, domain.ErrNotFound)
		if !reflect.DeepEqual(page, dto.CatalogPage{}) {
			t.Fatal("unsupported track leaked metadata")
		}
	})
}

func TestReadDefinitionStaffOwnershipPublicationAndCloning(t *testing.T) {
	for _, published := range []bool{false, true} {
		d := catalogDefinition("roadmap", contenttrack.BeyondLeetcode, published)
		s, store := setup(t, d)
		for _, a := range []domain.Actor{domain.Actor{}, learner, {UserID: "other", Role: rbac.RoleModerator}, {Role: rbac.RoleAdmin}, {UserID: "x", Role: "unknown"}} {
			result, err := s.ReadDefinition(ctx, a, d.ID)
			wantErr(t, err, domain.ErrForbidden)
			if !reflect.DeepEqual(result, domain.Roadmap{}) {
				t.Fatal("unauthorized author read returned data")
			}
		}
		for _, a := range []domain.Actor{staff, {UserID: "admin", Role: rbac.RoleAdmin}} {
			result, err := s.ReadDefinition(ctx, a, d.ID)
			must(t, err)
			if !reflect.DeepEqual(result, store.state.roadmaps[d.ID]) || result.OwnerID != staff.UserID || result.Track != contenttrack.BeyondLeetcode || result.Published != published {
				t.Fatalf("definition changed ownership/classification: %+v", result)
			}
			result.Nodes[0].Reading = "changed"
			result.Nodes[0].Practice[0].ID = "changed"
			result.Nodes[0].Resources[0].URL = "changed"
			result.Nodes[1].Prerequisites[0] = "changed"
			original := store.state.roadmaps[d.ID]
			if original.Nodes[0].Reading != "PRIVATE_READING_A" || original.Nodes[0].Practice[0].ID != "PRIVATE_PROBLEM" || original.Nodes[0].Resources[0].URL != "https://example.org/PRIVATE_LINK" || original.Nodes[1].Prerequisites[0] != "a" {
				t.Fatal("author read aliases stored definition")
			}
		}
		if !published {
			_, err := s.Read(ctx, staff, d.ID, clockAt(testNow))
			wantErr(t, err, domain.ErrNotFound)
			page, err := s.Catalog(ctx, staff, "", "", 50, clockAt(testNow))
			must(t, err)
			if len(page.Items) != 0 {
				t.Fatal("author read bypass spread to catalog")
			}
		}
	}
}

func TestReadDefinitionErrorsNeverReturnPartialDefinition(t *testing.T) {
	for _, failure := range []string{"begin", "roadmap", "commit", "missing", "corrupt"} {
		t.Run(failure, func(t *testing.T) {
			s, store := setup(t, definition())
			want := errStorage
			switch failure {
			case "missing":
				delete(store.state.roadmaps, "roadmap")
				want = domain.ErrNotFound
			case "corrupt":
				r := store.state.roadmaps["roadmap"]
				r.Track = "unknown"
				store.state.roadmaps[r.ID] = r
				want = domain.ErrInvalid
			default:
				store.state.fail = failure
			}
			result, err := s.ReadDefinition(ctx, staff, "roadmap")
			wantErr(t, err, want)
			if !reflect.DeepEqual(result, domain.Roadmap{}) {
				t.Fatal("failed author read exposed definition")
			}
		})
	}
}

func TestReadDefinitionClonesEvenWhenPortReturnsAliasedSlices(t *testing.T) {
	original := roadmapFromDefinition(definition(), staff.UserID)
	probe := &catalogProbeStore{base: newStore(), rawDefinition: &original}
	s := NewService(probe)
	_, err := s.ReadDefinition(ctx, learner, original.ID)
	wantErr(t, err, domain.ErrForbidden)
	if probe.transactions != 0 {
		t.Fatal("non-staff author read reached storage")
	}
	result, err := s.ReadDefinition(ctx, staff, original.ID)
	must(t, err)
	result.Nodes[0].Reading = "changed"
	result.Nodes[0].Practice[0].ID = "changed"
	result.Nodes[0].Resources[0].URL = "changed"
	result.Nodes[1].Prerequisites[0] = "changed"
	if !reflect.DeepEqual(original, roadmapFromDefinition(definition(), staff.UserID)) {
		t.Fatal("ReadDefinition did not detach all definition slices")
	}
}

func TestCatalogGuestSkipsPersonalStorageAndClockIsRechecked(t *testing.T) {
	s, store := setup(t, catalogDefinition("roadmap", contenttrack.BeyondLeetcode, true))
	for _, failure := range []string{"progress", "solved"} {
		store.state.fail = failure
		page, err := s.Catalog(ctx, domain.Actor{PremiumUntil: testNow.Add(time.Hour)}, "", "", 1, clockAt(testNow))
		must(t, err)
		assertCatalogSafe(t, page)
		if page.Items[0].Access != contenttrack.Teaser || page.Items[0].Completed != 0 {
			t.Fatal("guest used expiry or personal state")
		}
	}
	store.state.fail = ""
	a := learner
	a.PremiumUntil = testNow.Add(time.Second)
	before, err := s.Catalog(ctx, a, "", "", 1, clockAt(testNow))
	must(t, err)
	atExpiry, err := s.Catalog(ctx, a, "", "", 1, clockAt(a.PremiumUntil))
	must(t, err)
	if before.Items[0].Access != contenttrack.Full || atExpiry.Items[0].Access != contenttrack.Teaser {
		t.Fatal("catalog cached access across exact expiry")
	}
	assertCatalogSafe(t, before)
	assertCatalogSafe(t, atExpiry)
}
