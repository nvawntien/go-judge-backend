package problem

import (
	"context"
	"errors"
	"testing"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/pkg/response"
	"go-judge-system/services/problem/internal/application/dto"
	"go-judge-system/services/problem/internal/domain/entity"
)

func appCode(err error) int {
	var e *response.AppError
	if errors.As(err, &e) {
		return e.Code
	}
	if err != nil {
		return -1
	}
	return 0
}

func TestUpdateAuthorizationBeforeTrackConflict(t *testing.T) {
	for _, stored := range []contenttrack.Track{contenttrack.DSA, contenttrack.BeyondLeetcode, "system-design", ""} {
		for _, hidden := range []bool{false, true} {
			for _, actor := range []struct {
				role rbac.Role
				id   string
			}{{rbac.RoleUser, "owner"}, {rbac.RoleUser, "other"}, {rbac.RoleModerator, "other"}, {rbac.RoleAdmin, "owner"}} {
				for _, supplied := range []*contenttrack.Track{nil, ptrTrack(contenttrack.DSA), ptrTrack(contenttrack.BeyondLeetcode)} {
					p := matrixProblem("owner", hidden)
					p.Track = stored
					repo := &accessMatrixProblemRepository{problem: p}
					title := "Updated fixture"
					_, err := NewUpdateProblemUseCase(repo, nil).Execute(context.Background(), matrixClaims(actor.role, actor.id), dto.ProblemIDRequest{ID: p.ID}, dto.UpdateProblemRequest{Title: &title, Track: supplied})
					want := 0
					switch {
					case !stored.Valid():
						want = 40000
					case actor.role == rbac.RoleUser && (actor.id != "owner" || !hidden):
						want = 40300
					case stored == contenttrack.BeyondLeetcode && actor.role == rbac.RoleUser:
						want = 40300
					case supplied != nil && *supplied != stored:
						want = 40900
					}
					if appCode(err) != want {
						t.Fatalf("stored=%q hidden=%v actor=%v supplied=%v: got %v want %d", stored, hidden, actor, supplied, err, want)
					}
					if want != 0 && (repo.updated != nil || p.Title == title) {
						t.Fatal("denied update changed fields")
					}
				}
			}
		}
	}
	// Syntax is rejected before even loading an unauthorized/nonexistent target.
	_, err := NewUpdateProblemUseCase(nil, nil).Execute(context.Background(), matrixClaims(rbac.RoleUser, "other"), dto.ProblemIDRequest{ID: 42}, dto.UpdateProblemRequest{Track: ptrTrack("system-design")})
	if appCode(err) != 40000 {
		t.Fatalf("invalid syntax: %v", err)
	}
}
func ptrTrack(t contenttrack.Track) *contenttrack.Track { return &t }

func TestPremiumCreateAndMutationsRequireStaff(t *testing.T) {
	for _, role := range []rbac.Role{rbac.RoleUser, rbac.RoleModerator, rbac.RoleAdmin} {
		repo := &accessMatrixProblemRepository{problem: matrixProblem("owner", true)}
		repo.problem.Track = contenttrack.BeyondLeetcode
		claims := matrixClaims(role, "owner")
		ctx := context.Background()
		id := dto.ProblemIDRequest{ID: 42}
		_, err := NewCreateProblemUseCase(repo, nil).Execute(ctx, claims, dto.CreateProblemRequest{Track: ptrTrack(contenttrack.BeyondLeetcode), Title: "Premium", Description: "Description", InputFormat: "Input", OutputFormat: "Output", Difficulty: "easy"})
		if role == rbac.RoleUser {
			if appCode(err) != 40300 || repo.created != nil {
				t.Fatal("learner created premium problem", err)
			}
			if err := NewDeleteProblemUseCase(repo).Execute(ctx, claims, id); appCode(err) != 40300 || repo.deleted != 0 {
				t.Fatal("learner deleted premium problem", err)
			}
			continue
		}
		if err != nil || repo.created == nil || repo.created.Track != contenttrack.BeyondLeetcode || !repo.created.IsHidden {
			t.Fatal("staff draft", err)
		}
		if _, err := NewPublishProblemUseCase(repo).Execute(ctx, claims, id); err != nil || repo.updated == nil || repo.updated.IsHidden {
			t.Fatal("publish", err)
		}
		repo.problem = repo.updated
		repo.updated = nil
		if _, err := NewHiddenProblemUseCase(repo).Execute(ctx, claims, id); err != nil || repo.updated == nil || !repo.updated.IsHidden {
			t.Fatal("hide", err)
		}
		if err := NewDeleteProblemUseCase(repo).Execute(ctx, claims, id); err != nil || repo.deleted != id.ID {
			t.Fatal("delete", err)
		}
	}
}

func TestDSAPublicationRetainsPrerequisitesAndIdempotence(t *testing.T) {
	for _, hidden := range []bool{false, true} {
		repo := &accessMatrixProblemRepository{problem: matrixProblem("owner", hidden)}
		_, err := NewPublishProblemUseCase(repo).Execute(context.Background(), matrixClaims(rbac.RoleAdmin, "staff"), dto.ProblemIDRequest{ID: 42})
		if err != nil || repo.updated == nil || repo.updated.IsHidden {
			t.Fatalf("DSA publish: %v", err)
		}
		repo = &accessMatrixProblemRepository{problem: matrixProblem("owner", hidden)}
		repo.problem.Tags = []entity.Tag{{ID: 1, IsActive: false}}
		_, err = NewPublishProblemUseCase(repo).Execute(context.Background(), matrixClaims(rbac.RoleAdmin, "staff"), dto.ProblemIDRequest{ID: 42})
		if appCode(err) != 40000 || repo.updated != nil {
			t.Fatalf("inactive tag: %v", err)
		}
	}
}

func TestQueueTemplateRequiresStaffAndSchema(t *testing.T) {
	t.Setenv("LEARNING_PRACTICE_TLS_DIR", "fixture")
	for _, flag := range []string{"PREMIUM_PRACTICE_ENABLED", "QUIZ_DIFFICULTY_ENABLED", "CODING_REFERENCE_ENABLED", "CPP_TEMPLATE_ENABLED"} {
		t.Setenv(flag, "true")
	}
	req := dto.CreateProblemRequest{Title: "Queue", Description: "FIFO", InputFormat: "Operation", OutputFormat: "Value", Difficulty: "easy", JudgeMode: "cpp-queue-v1", StarterCode: "void queue_push(int); int queue_pop();", ForbidIncludes: true}
	for _, role := range []rbac.Role{rbac.RoleUser, rbac.RoleModerator, rbac.RoleAdmin} {
		repo := &accessMatrixProblemRepository{}
		out, err := NewCreateProblemUseCase(repo, nil).Execute(t.Context(), matrixClaims(role, "owner"), req)
		if role == rbac.RoleUser {
			if appCode(err) != 40300 || repo.created != nil {
				t.Fatal("learner authoring allowed")
			}
		} else if err != nil || repo.created == nil || out.StarterCode != req.StarterCode || !out.ForbidIncludes || out.JudgeMode != req.JudgeMode {
			t.Fatal("staff creation", err)
		}
	}
	t.Setenv("CPP_TEMPLATE_ENABLED", "false")
	repo := &accessMatrixProblemRepository{}
	if _, err := NewCreateProblemUseCase(repo, nil).Execute(t.Context(), matrixClaims(rbac.RoleAdmin, "owner"), req); err == nil || repo.created != nil {
		t.Fatal("unsupported schema accepted template")
	}
}
