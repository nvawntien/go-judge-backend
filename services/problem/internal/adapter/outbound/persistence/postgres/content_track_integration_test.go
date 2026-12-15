package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"go-judge-system/pkg/auth"
	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/pkg/schema"
	"go-judge-system/services/problem/internal/adapter/outbound/persistence/postgres"
	"go-judge-system/services/problem/internal/application/dto"
	"go-judge-system/services/problem/internal/application/port/outbound"
	admin "go-judge-system/services/problem/internal/application/usecase/admin/problem"
	user "go-judge-system/services/problem/internal/application/usecase/user/problem"
	"go-judge-system/services/problem/internal/domain/entity"
)

const (
	trackOwner       = "10000000-0000-4000-8000-000000000001"
	trackOther       = "10000000-0000-4000-8000-000000000002"
	trackStaff       = "10000000-0000-4000-8000-000000000003"
	trackFormerStaff = "10000000-0000-4000-8000-000000000004"
)

func trackCode(err error) int {
	var app *response.AppError
	if errors.As(err, &app) {
		return app.Code
	}
	if err != nil {
		return -1
	}
	return 0
}

func TestContentTrackPostgresAccessMatrix(t *testing.T) {
	db, repo, tags := mutationFixture(t)
	ctx := context.Background()
	// The dedicated runner removes CHECKs only on this enrolled empty fixture.
	// This also proves runtime schemas cannot accidentally accept these fixtures.
	var checks int64
	requireMutation(t, db.Raw("SELECT count(*) FROM pg_constraint WHERE conname IN ('problems_track_dsa_only','problems_track_supported')").Scan(&checks).Error)
	if checks != 0 {
		t.Fatal("dedicated disposable content-track fixture required")
	}
	requireMutation(t, db.Exec("INSERT INTO tags(id,name,slug,is_active) VALUES(1,'Graph','graph',true),(2,'Inactive','inactive',false)").Error)
	for i := 1; i <= 57; i++ {
		track := contenttrack.DSA
		hidden := false
		if i > 25 && i <= 55 {
			track = contenttrack.BeyondLeetcode
			hidden = true
		}
		if i == 56 {
			hidden = true
		}
		if i == 57 {
			track = "system-design"
		}
		p := &entity.Problem{Track: track, Title: fmt.Sprintf("path_%% %d", i), TitleSlug: fmt.Sprintf("fixture-%d", i), Description: "Synthetic fixture", InputFormat: "in", OutputFormat: "out", Difficulty: entity.Hard, TimeLimit: 2.5, MemoryLimit: 128, AuthorID: trackOwner, IsHidden: hidden, CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
		if track == contenttrack.DSA {
			requireMutation(t, repo.Create(ctx, p))
		} else {
			// Only this disposable matrix admits premium and unknown tracks.
			// Seed catalog rows directly, outside the DSA-only review lifecycle.
			// The track matrix predates Problem 15 and has no component columns.
			requireMutation(t, db.Omit("JudgeMode", "StarterCode", "ForbidIncludes").Create(&postgres.ProblemDAO{
				Track: track, Title: p.Title, TitleSlug: p.TitleSlug, Description: p.Description,
				InputFormat: p.InputFormat, OutputFormat: p.OutputFormat, Difficulty: "hard",
				TimeLimit: p.TimeLimit, MemoryLimit: p.MemoryLimit, AuthorID: trackOwner,
				IsHidden: hidden, CreatedAt: p.CreatedAt,
			}).Error)
		}
		requireMutation(t, db.Exec("UPDATE problems SET is_hidden=? WHERE id=?", hidden, i).Error)
		requireMutation(t, db.Exec("INSERT INTO problem_tags VALUES(?,1),(?,2)", i, i).Error)
	}
	var anchors int64
	requireMutation(t, db.Raw("SELECT count(*) FROM review_contents WHERE kind='problem' AND track='dsa' AND author_id=?", trackOwner).Scan(&anchors).Error)
	if anchors != 26 {
		t.Fatalf("DSA review identities: got %d, want 26", anchors)
	}
	t.Run("schema cutover rejects old startup", func(t *testing.T) {
		sqlDB, err := db.DB()
		requireMutation(t, err)
		if schema.VerifyVersion(ctx, sqlDB, "problem_mutation_test", 1) == nil {
			t.Fatal("old startup accepted new schema")
		}
		requireMutation(t, schema.VerifyVersion(ctx, sqlDB, "problem_mutation_test", schema.ProblemVersion))
	})
	t.Run("combined predicates and deterministic pagination", func(t *testing.T) {
		page, err := user.NewListProblemsUseCase(repo).Execute(ctx, dto.ListProblemsRequest{Page: 2, Limit: 20, Difficulty: "hard", Search: "_%", TagSlug: "graph"})
		requireMutation(t, err)
		if page.Total != 25 || len(page.Items) != 5 || page.Items[0].ID != 5 || page.Items[4].ID != 1 {
			t.Fatalf("page total=%d items=%v", page.Total, page.Items)
		}
		for _, p := range page.Items {
			if p.Track != contenttrack.DSA || p.AuthorID != "" || p.IsHidden {
				t.Fatal("public classification/privacy")
			}
		}
		selected := contenttrack.BeyondLeetcode
		page, err = user.NewListProblemsUseCase(repo).Execute(ctx, dto.ListProblemsRequest{Track: &selected})
		requireMutation(t, err)
		if page.Total != 0 || len(page.Items) != 0 {
			t.Fatal("premium filter disclosed content")
		}
		page, err = user.NewListProblemsUseCase(repo).Execute(ctx, dto.ListProblemsRequest{TagSlug: "inactive"})
		requireMutation(t, err)
		if page.Total != 0 {
			t.Fatal("inactive public tag")
		}
		page, err = user.NewListMyProblemsUseCase(repo).Execute(ctx, auth.Claims{UserID: trackOwner, Role: rbac.RoleUser}, dto.ListProblemsRequest{TagSlug: "inactive"})
		requireMutation(t, err)
		if page.Total != 26 {
			t.Fatalf("owner total %d", page.Total)
		}
		page, err = admin.NewListProblemsUseCase(repo).Execute(ctx, auth.Claims{UserID: trackStaff, Role: rbac.RoleModerator}, dto.ListProblemsRequest{Track: &selected})
		requireMutation(t, err)
		if page.Total != 30 {
			t.Fatalf("staff premium total %d", page.Total)
		}
		count, err := repo.Count(ctx, "", "", "", true, outbound.CatalogTracks{AllowPremium: true})
		requireMutation(t, err)
		if count != 56 {
			t.Fatalf("unknown classification included: %d", count)
		}
	})
	t.Run("empty pages owners and deleted visibility", func(t *testing.T) {
		for _, req := range []dto.ListProblemsRequest{{Page: 99, Limit: 20}, {Search: "no matching fixture"}, {TagSlug: "unknown"}} {
			page, err := user.NewListProblemsUseCase(repo).Execute(ctx, req)
			requireMutation(t, err)
			if len(page.Items) != 0 {
				t.Fatal("empty page contains data")
			}
			if req.Page == 99 && page.Total != 25 {
				t.Fatal("out-of-range page lost total")
			}
		}
		page, err := user.NewListMyProblemsUseCase(repo).Execute(ctx, auth.Claims{UserID: trackOther, Role: rbac.RoleUser}, dto.ListProblemsRequest{})
		requireMutation(t, err)
		if page.Total != 0 {
			t.Fatal("owner isolation")
		}
		requireMutation(t, db.Exec("UPDATE problems SET deleted_at=now() WHERE id=1").Error)
		if _, err := user.NewGetProblemUseCase(repo).Execute(ctx, dto.ProblemSlugRequest{Slug: "fixture-1"}); trackCode(err) != 40400 {
			t.Fatal("deleted public read")
		}
		if _, err := admin.NewGetProblemUseCase(repo, postgres.NewTestCaseRepository(db)).Execute(ctx, auth.Claims{UserID: trackStaff, Role: rbac.RoleAdmin}, dto.ProblemIDRequest{ID: 1}); trackCode(err) != 40400 {
			t.Fatal("deleted staff read")
		}
		requireMutation(t, db.Exec("UPDATE problems SET deleted_at=NULL WHERE id=1").Error)
	})

	t.Run("premium direct reads owner nonowner and staff", func(t *testing.T) {
		for _, hidden := range []bool{true, false} {
			requireMutation(t, db.Exec("UPDATE problems SET is_hidden=? WHERE id=26", hidden).Error)
			if _, err := user.NewGetProblemUseCase(repo).Execute(ctx, dto.ProblemSlugRequest{Slug: "fixture-26"}); trackCode(err) != 40400 {
				t.Fatalf("public: %v", err)
			}
			for _, actor := range []auth.Claims{{UserID: trackOther, Role: rbac.RoleUser, PremiumUntil: time.Now().Add(time.Hour)}, {UserID: trackStaff, Role: rbac.RoleModerator}} {
				got, err := user.NewGetProblemUseCase(repo).Execute(ctx, dto.ProblemSlugRequest{Slug: "fixture-26", Actor: actor})
				if hidden && (trackCode(err) != 40400 || got.ID != 0) || !hidden && (err != nil || got.ID != 26 || got.Track != contenttrack.BeyondLeetcode) {
					t.Fatalf("private statement hidden=%t: %v", hidden, err)
				}
			}
			for _, claims := range []auth.Claims{{UserID: trackOwner, Role: rbac.RoleUser}, {UserID: trackOther, Role: rbac.RoleUser}, {UserID: trackStaff, Role: rbac.RoleModerator}, {UserID: trackOwner, Role: rbac.RoleAdmin}} {
				got, err := admin.NewGetProblemUseCase(repo, postgres.NewTestCaseRepository(db)).Execute(ctx, claims, dto.ProblemIDRequest{ID: 26})
				if claims.Role == rbac.RoleUser {
					if trackCode(err) != 40400 {
						t.Fatalf("User %s: %v", claims.UserID, err)
					}
				} else {
					requireMutation(t, err)
					if got.Track != contenttrack.BeyondLeetcode {
						t.Fatal("inspection track")
					}
				}
			}
		}
	})
	t.Run("authorization before conflict is atomic", func(t *testing.T) {
		title := "Must remain unchanged"
		for _, id := range []int64{1, 26, 56} {
			for _, claims := range []auth.Claims{{UserID: trackOwner, Role: rbac.RoleUser}, {UserID: trackOther, Role: rbac.RoleUser}, {UserID: trackStaff, Role: rbac.RoleModerator}, {UserID: trackOwner, Role: rbac.RoleAdmin}} {
				for _, value := range []contenttrack.Track{contenttrack.DSA, contenttrack.BeyondLeetcode} {
					_, err := admin.NewUpdateProblemUseCase(repo, tags).Execute(ctx, claims, dto.ProblemIDRequest{ID: id}, dto.UpdateProblemRequest{Track: &value, Title: &title})
					want := 40300
					if claims.Role != rbac.RoleUser || claims.UserID == trackOwner && id == 56 {
						if (value == contenttrack.BeyondLeetcode) != (id == 26) {
							want = 40900
						} else {
							want = 0
						}
					}
					if trackCode(err) != want {
						t.Fatalf("id=%d role=%s actor=%s track=%s got=%v want=%d", id, claims.Role, claims.UserID, value, err, want)
					}
					if want != 0 {
						var name string
						requireMutation(t, db.Raw("SELECT title FROM problems WHERE id=?", id).Scan(&name).Error)
						if name == title {
							t.Fatal("denied update leaked mutation")
						}
					}
					requireMutation(t, db.Exec("UPDATE problems SET title='Synthetic fixture' WHERE id=?", id).Error)
				}
			}
		}
	})
	t.Run("real HTTP RPC and Redis containment", func(t *testing.T) { testContentTrackTransports(t, db, repo, tags) })

}
