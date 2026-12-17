package problem

import (
	"context"
	"errors"
	"testing"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/dto"
	"go-judge-system/services/problem/internal/application/port/outbound"
	"go-judge-system/services/problem/internal/domain"
	"go-judge-system/services/problem/internal/domain/entity"
)

type paidProblemRepo struct {
	outbound.ProblemRepository
	row *entity.Problem
}

func (p paidProblemRepo) GetBySlug(context.Context, string) (*entity.Problem, error) {
	return p.row, nil
}

func TestPaidProblemVisibility(t *testing.T) {
	row := &entity.Problem{Track: contenttrack.BeyondLeetcode, Description: "private statement"}
	u := NewGetProblemUseCase(paidProblemRepo{row: row})
	paid := auth.Claims{UserID: "learner", Role: rbac.RoleUser, PremiumUntil: time.Now().Add(time.Hour)}
	for _, tc := range []struct {
		actor   auth.Claims
		allowed bool
	}{
		{auth.Claims{}, false}, {auth.Claims{UserID: "free", Role: rbac.RoleUser}, false},
		{auth.Claims{UserID: "expired", Role: rbac.RoleUser, PremiumUntil: time.Now()}, false},
		{paid, true}, {auth.Claims{UserID: "staff", Role: rbac.RoleModerator}, true},
	} {
		for _, hidden := range []bool{false, true} {
			row.IsHidden = hidden
			got, err := u.Execute(context.Background(), dto.ProblemSlugRequest{Slug: "fixture", Actor: tc.actor})
			if tc.allowed && !hidden {
				if err != nil || got.Description != row.Description {
					t.Fatalf("detail %v", err)
				}
			} else if !errors.Is(err, domain.ErrProblemNotFound) || got.Description != "" {
				t.Fatal("protected statement leaked")
			}
		}
	}
}

type taggedCatalog struct {
	outbound.ProblemRepository
	calls int
}

func (r *taggedCatalog) List(_ context.Context, _, _ int, _, _, slug string, hidden bool, tracks outbound.CatalogTracks) ([]*entity.Problem, error) {
	r.calls++
	if hidden || !tracks.AllowPremium || tracks.Track != contenttrack.BeyondLeetcode || slug != "company-example" {
		return nil, errors.New("unsafe selection")
	}
	return []*entity.Problem{{Track: tracks.Track, Description: "private", AuthorID: "private", Tags: []entity.Tag{{Slug: slug, IsActive: true}, {Slug: "inactive"}}}}, nil
}
func (r *taggedCatalog) Count(_ context.Context, _, _, slug string, hidden bool, tracks outbound.CatalogTracks) (int64, error) {
	r.calls++
	if hidden || !tracks.AllowPremium || tracks.Track != contenttrack.BeyondLeetcode || slug != "company-example" {
		return 0, errors.New("unsafe count")
	}
	return 1, nil
}

func TestCompanyCatalogRejectsPrivatePredicatesBeforeLookup(t *testing.T) {
	track := contenttrack.Track(contenttrack.BeyondLeetcode)
	for _, tc := range []struct {
		actor auth.Claims
		full  bool
	}{
		{auth.Claims{}, false},
		{auth.Claims{UserID: "free", Role: rbac.RoleUser}, false},
		{auth.Claims{Role: rbac.RoleAdmin}, false},
		{auth.Claims{UserID: "expired", Role: rbac.RoleUser, PremiumUntil: time.Now().Add(-time.Second)}, false},
		{auth.Claims{UserID: "paid", Role: rbac.RoleUser, PremiumUntil: time.Now().Add(time.Hour)}, true},
		{auth.Claims{UserID: "moderator", Role: rbac.RoleModerator}, true},
	} {
		repo := &taggedCatalog{}
		got, err := NewListProblemsUseCase(repo).Execute(context.Background(), dto.ListProblemsRequest{Actor: tc.actor, Track: &track, TagSlug: " Company-Example "})
		if err != nil {
			t.Fatal(err)
		}
		if !tc.full {
			if repo.calls != 0 || len(got.Items) != 0 || got.Total != 0 {
				t.Fatal("inferred company membership")
			}
			continue
		}
		if repo.calls != 2 || len(got.Items) != 1 || got.Total != 1 {
			t.Fatal("missing result")
		}
		item := got.Items[0]
		if item.AuthorID != "" || item.Description != "" || len(item.Tags) != 1 || item.Tags[0].Slug != "company-example" {
			t.Fatal("unsafe catalog projection")
		}
	}
}
