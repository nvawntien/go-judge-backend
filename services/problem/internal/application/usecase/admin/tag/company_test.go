package tag

import (
	"context"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/dto"
	"testing"
)

func TestCompanyAttribution(t *testing.T) {
	ctx := context.Background()
	repo := &tagAccessMatrixRepository{tag: activeTag()}
	staff := tagClaims(rbac.RoleModerator)
	create := NewCreateTagUseCase(repo)
	req := dto.CreateTagRequest{Name: "Example", Slug: " Company / Example ", Description: " "}
	if _, err := create.Execute(ctx, staff, req); err == nil || repo.created {
		t.Fatal("unattributed company persisted")
	}
	req.Description = "Synthetic exercise"
	if _, err := create.Execute(ctx, tagClaims(rbac.RoleUser), req); err == nil || repo.created {
		t.Fatal("learner created tag")
	}
	result, err := create.Execute(ctx, staff, req)
	if err != nil || result.Slug != "company-example" || !repo.created {
		t.Fatal("company missing", err)
	}
	update := NewUpdateTagUseCase(repo)
	id := dto.TagIDRequest{ID: repo.tag.ID}
	if _, err = update.Execute(ctx, staff, id, dto.UpdateTagRequest{Slug: &result.Slug, Description: &req.Description}); err == nil || repo.updated {
		t.Fatal("ordinary tag reclassified")
	}
	repo.tag.Name, repo.tag.Slug, repo.tag.Description = req.Name, result.Slug, req.Description
	blank, other, topic := " ", "Different", "arrays"
	for _, change := range []dto.UpdateTagRequest{{Name: &other}, {Description: &blank}, {Slug: &topic}} {
		if _, err = update.Execute(ctx, staff, id, change); err == nil || repo.updated {
			t.Fatal("company identity lost")
		}
	}
	source := "Synthetic exercise published by the course team"
	if _, err = update.Execute(ctx, staff, id, dto.UpdateTagRequest{Description: &source}); err != nil || !repo.updated {
		t.Fatal("attribution edit failed", err)
	}
}
