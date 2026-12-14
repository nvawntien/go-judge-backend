package problem

import (
	"context"
	"errors"
	"testing"
	"time"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
)

func TestMetadataTrackCacheMatrix(t *testing.T) {
	for _, track := range []contenttrack.Track{contenttrack.BeyondLeetcode, "system-design", ""} {
		for _, hidden := range []bool{false, true} {
			for _, role := range []rbac.Role{rbac.RoleUser, rbac.RoleModerator, rbac.RoleAdmin} {
				metadata := cachedProblem(42, hidden, "owner")
				metadata.Track = track
				for _, warm := range []bool{false, true} {
					repo := &fakeSubmissionProblemRepository{metadata: map[int64]outbound.SubmissionProblemMetadata{42: metadata}}
					cache := &fakeSubmissionProblemCache{entries: map[int64]outbound.SubmissionProblemMetadata{}}
					if warm {
						cache.entries[42] = metadata
					}
					_, err := newCachedUseCase(repo, cache).Execute(context.Background(), cachedRequest(42, role, "owner"))
					if !errors.Is(err, domain.ErrProblemNotFound) {
						t.Fatalf("track=%q hidden=%v role=%s warm=%v: %v", track, hidden, role, warm, err)
					}
				}
				p := canonicalProblem(hidden, "owner")
				p.Track = track
				if _, err := NewGetProblemUseCase(&fakeProblemRepository{problem: p}).Execute(context.Background(), cachedRequest(42, role, "owner")); !errors.Is(err, domain.ErrProblemNotFound) {
					t.Fatalf("uncached %s: %v", role, err)
				}
			}
		}
	}
}
func TestMissingCacheTrackReloadsCanonicalDSA(t *testing.T) {
	invalid := cachedProblem(42, false, "owner")
	invalid.Track = ""
	valid := cachedProblem(42, false, "owner")
	repo := &fakeSubmissionProblemRepository{metadata: map[int64]outbound.SubmissionProblemMetadata{42: valid}}
	cache := &fakeSubmissionProblemCache{entries: map[int64]outbound.SubmissionProblemMetadata{42: invalid}}
	got, err := newCachedUseCase(repo, cache).Execute(context.Background(), cachedRequest(42, rbac.RoleUser, "reader"))
	if err != nil || got.Track != contenttrack.DSA || repo.callCount(42) != 1 {
		t.Fatalf("reload got=%v error=%v calls=%d", got, err, repo.callCount(42))
	}
}
func TestCacheOutageCannotAuthorizePremium(t *testing.T) {
	metadata := cachedProblem(42, false, "owner")
	metadata.Track = contenttrack.BeyondLeetcode
	repo := &fakeSubmissionProblemRepository{metadata: map[int64]outbound.SubmissionProblemMetadata{42: metadata}}
	cache := &fakeSubmissionProblemCache{getErr: errors.New("fixture outage"), setErr: errors.New("fixture outage")}
	if _, err := newCachedUseCase(repo, cache).Execute(context.Background(), cachedRequest(42, rbac.RoleAdmin, "owner")); !errors.Is(err, domain.ErrProblemNotFound) {
		t.Fatal(err)
	}
}

func TestPremiumPracticeRechecksSharedMetadata(t *testing.T) {
	meta := cachedProblem(42, false, "owner")
	meta.Track = contenttrack.BeyondLeetcode
	repo := &fakeSubmissionProblemRepository{metadata: map[int64]outbound.SubmissionProblemMetadata{42: meta}}
	cache := &fakeSubmissionProblemCache{entries: map[int64]outbound.SubmissionProblemMetadata{}}
	uc := newCachedUseCase(repo, cache)
	now := time.Now()
	future := now.Add(time.Hour).Unix()
	for _, tc := range []struct {
		role   rbac.Role
		expiry int64
		grant  bool
	}{
		{rbac.RoleUser, future, true}, {rbac.RoleUser, 0, false}, {rbac.RoleUser, now.Unix(), false},
		{rbac.RoleAdmin, 0, true}, {rbac.RoleModerator, 0, true}, {rbac.RoleUser, 253402300800, false},
	} {
		req := cachedRequest(42, tc.role, "reader")
		req.ActorPremiumUntil = &tc.expiry
		got, err := uc.Execute(context.Background(), req)
		if tc.grant && (err != nil || got.Track != meta.Track) || !tc.grant && !errors.Is(err, domain.ErrProblemNotFound) {
			t.Fatalf("%+v: %v", tc, err)
		}
		if tc.role == rbac.RoleUser && canAccessPractice(meta.Track, true, "owner", req, now) {
			t.Fatal("payment bypassed visibility")
		}
	}
	if repo.callCount(42) != 1 {
		t.Fatal("expected one shared metadata load")
	}
}
