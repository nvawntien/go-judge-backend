package learning

import (
	"context"
	"errors"
	"go-judge-system/services/learning/internal/application/port/inbound"
	"sort"
	"sync"
	"testing"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/learning/internal/application/dto"
	"go-judge-system/services/learning/internal/application/port/outbound"
	"go-judge-system/services/learning/internal/domain"
)

var testNow = time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
var ctx = context.Background()
var staff = domain.Actor{UserID: "author", Role: rbac.RoleModerator}
var learner = domain.Actor{UserID: "alice", Role: rbac.RoleUser}
var errStorage = errors.New("storage unavailable")

type progressKey struct{ user, roadmap string }
type memoryTx struct {
	roadmaps map[string]domain.Roadmap
	progress map[progressKey]domain.Progress
	solved   map[string]map[domain.Item]bool
	fail     string
}
type memoryStore struct {
	mu    sync.Mutex
	state *memoryTx
}

func newStore() *memoryStore {
	return &memoryStore{state: &memoryTx{roadmaps: map[string]domain.Roadmap{}, progress: map[progressKey]domain.Progress{}, solved: map[string]map[domain.Item]bool{}}}
}
func (s *memoryStore) Transact(ctx context.Context, f func(outbound.LearningTx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.state.fail == "begin" {
		return errStorage
	}
	copy := &memoryTx{roadmaps: map[string]domain.Roadmap{}, progress: map[progressKey]domain.Progress{}, solved: map[string]map[domain.Item]bool{}, fail: s.state.fail}
	for id, r := range s.state.roadmaps {
		copy.roadmaps[id] = r.Clone()
	}
	for k, p := range s.state.progress {
		copy.progress[k] = p.Clone()
	}
	for user, items := range s.state.solved {
		copy.solved[user] = map[domain.Item]bool{}
		for item, v := range items {
			copy.solved[user][item] = v
		}
	}
	if err := f(copy); err != nil {
		return err
	}
	if s.state.fail == "commit" {
		return errStorage
	}
	s.state = copy
	return nil
}
func (s *memoryTx) Roadmap(id string) (domain.Roadmap, error) {
	if s.fail == "roadmap" {
		return domain.Roadmap{}, errStorage
	}
	r, ok := s.roadmaps[id]
	if !ok {
		return r, domain.ErrNotFound
	}
	return r.Clone(), nil
}
func (s *memoryTx) PublishedRoadmaps(after string, track contenttrack.Track, limit int) ([]domain.Roadmap, error) {
	if s.fail == "catalog" {
		return nil, errStorage
	}
	ids := []string{}
	for id, r := range s.roadmaps {
		if r.Published && id > after && (track == "" || r.Track == track) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	if len(ids) > limit {
		ids = ids[:limit]
	}
	result := make([]domain.Roadmap, 0, len(ids))
	for _, id := range ids {
		result = append(result, s.roadmaps[id].Clone())
	}
	return result, nil
}
func (s *memoryTx) PutRoadmap(r domain.Roadmap) error {
	s.roadmaps[r.ID] = r.Clone()
	if s.fail == "put-roadmap" {
		return errStorage
	}
	return nil
}
func (s *memoryTx) Progress(user, id string) (domain.Progress, error) {
	if s.fail == "progress" {
		return domain.Progress{}, errStorage
	}
	return s.progress[progressKey{user, id}].Clone(), nil
}
func (s *memoryTx) PutProgress(user, id string, p domain.Progress) error {
	s.progress[progressKey{user, id}] = p.Clone()
	if s.fail == "put-progress" {
		return errStorage
	}
	return nil
}
func (s *memoryTx) Solved(user string) (map[domain.Item]bool, error) {
	if s.fail == "solved" {
		return nil, errStorage
	}
	copy := map[domain.Item]bool{}
	for k, v := range s.solved[user] {
		copy[k] = v
	}
	return copy, nil
}
func (s *memoryTx) MarkSolved(user string, item domain.Item) error {
	if s.solved[user] == nil {
		s.solved[user] = map[domain.Item]bool{}
	}
	s.solved[user][item] = true
	if s.fail == "mark-solved" {
		return errStorage
	}
	return nil
}
func (s *memoryTx) Followed(user string) ([]string, error) {
	if s.fail == "followed" {
		return nil, errStorage
	}
	var ids []string
	for k, p := range s.progress {
		if k.user == user && p.Followed {
			ids = append(ids, k.roadmap)
		}
	}
	return ids, nil
}
func definition() dto.Definition {
	return dto.Definition{ID: "roadmap", Title: "Roadmap", Track: contenttrack.DSA, Published: true, Nodes: []domain.Node{
		{ID: "a", Title: "A", Reading: "PRIVATE_READING_A", Practice: []domain.Item{{Kind: domain.Problem, ID: "PRIVATE_PROBLEM"}, {Kind: domain.Quiz, ID: "PRIVATE_QUIZ"}}, Resources: []domain.Resource{{Title: "PRIVATE_RESOURCE", URL: "https://example.org/PRIVATE_LINK"}}},
		{ID: "b", Title: "B", Reading: "PRIVATE_READING_B", Prerequisites: []string{"a"}, Practice: []domain.Item{{Kind: domain.Problem, ID: "PRIVATE_PROBLEM"}}},
	}}
}
func setup(t *testing.T, d dto.Definition) (inbound.LearningUseCase, *memoryStore) {
	t.Helper()
	store := newStore()
	s := NewService(store)
	must(t, s.Create(ctx, staff, d))
	return s, store
}
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func wantErr(t *testing.T, got, want error) {
	t.Helper()
	if !errors.Is(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
func get(t *testing.T, s inbound.LearningUseCase, a domain.Actor, id string, now time.Time) dto.RoadmapView {
	t.Helper()
	v, err := s.Read(ctx, a, id, clockAt(now))
	must(t, err)
	return v
}

// clockAt is a deterministic trusted clock; sampling occurs inside the transaction.
func clockAt(at time.Time) func() time.Time { return func() time.Time { return at } }
