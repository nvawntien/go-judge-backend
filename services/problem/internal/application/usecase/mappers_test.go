package usecase

import (
	"encoding/json"
	"strings"
	"testing"

	"go-judge-system/services/problem/internal/domain/entity"
)

func TestTestCaseMetadataDoesNotSerializeStorageKey(t *testing.T) {
	t.Parallel()
	problem := &entity.Problem{Track: "dsa", ID: 42}
	testcase := &entity.TestCase{ID: 7, ProblemID: 42, ZipObjectKey: "problems/42/testcases/v1.zip", TestCount: 2, Version: 1}

	for name, value := range map[string]any{
		"testcase metadata": MapTestCaseToMetadataResponse(testcase),
		"problem detail":    MapProblemToAdminDetailResponse(problem, testcase),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			body, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(body), "zip_object_key") || strings.Contains(string(body), testcase.ZipObjectKey) {
				t.Fatalf("response leaked testcase storage key: %s", body)
			}
		})
	}
}

func TestCatalogRepresentationPreservesDSAContentAndLimits(t *testing.T) {
	p := &entity.Problem{ID: 42, Track: "dsa", Title: "Fixture", TitleSlug: "fixture", Description: "Statement", InputFormat: "Input", OutputFormat: "Output", TimeLimit: 2.5, MemoryLimit: 128, AuthorID: "private-author", IsHidden: false}
	public := MapProblemToResponse(p, false)
	if public.Track != "dsa" || public.Description != p.Description || public.InputFormat != p.InputFormat || public.OutputFormat != p.OutputFormat || public.TimeLimit != 2.5 || public.MemoryLimit != 128 || public.AuthorID != "" || public.IsHidden {
		t.Fatal("public representation changed content/limits/privacy")
	}
	body, err := json.Marshal(public)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "author_id") || strings.Contains(string(body), "is_hidden") {
		t.Fatal("public private fields")
	}
}
