package testcase

import (
	"context"
	"errors"
	"mime/multipart"
	"testing"

	"go-judge-system/pkg/contenttrack"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/application/dto"
	"go-judge-system/services/problem/internal/domain"
)

func TestPremiumPackageMutationsRequireStaff(t *testing.T) {
	for _, role := range []rbac.Role{rbac.RoleUser, rbac.RoleModerator, rbac.RoleAdmin} {
		for _, hidden := range []bool{false, true} {
			p := testcaseProblem(hidden)
			p.Track = contenttrack.BeyondLeetcode
			repo := &accessMatrixProblemRepository{problem: p}
			packages := &accessMatrixTestCaseRepository{}
			if role != rbac.RoleUser {
				if !canMutateTestcase(testcaseClaims(role, "staff"), p) {
					t.Fatal("staff package denied")
				}
				err := NewDeleteTestCaseUseCase(repo, packages).Execute(t.Context(), testcaseClaims(role, "staff"), dto.ProblemIDRequest{ID: 42})
				if err != nil || !packages.deleted {
					t.Fatal("staff delete", err)
				}
				continue
			}
			// Nil storage would panic if upload attempts staging before denial.
			_, err := NewUploadTestCaseUseCase(repo, packages, nil).Execute(context.Background(), testcaseClaims(role, "owner"), dto.ProblemIDRequest{ID: 42}, dto.UploadTestCaseRequest{File: &multipart.FileHeader{Filename: "fixture.zip", Size: 1}})
			if !errors.Is(err, domain.ErrForbidden) {
				t.Fatalf("upload %s: %v", role, err)
			}
			err = NewDeleteTestCaseUseCase(repo, packages).Execute(context.Background(), testcaseClaims(role, "owner"), dto.ProblemIDRequest{ID: 42})
			if !errors.Is(err, domain.ErrForbidden) || packages.deleted {
				t.Fatalf("delete %s: %v", role, err)
			}
		}
	}
}

func TestPremiumPackageInspectionRequiresCurrentStaffClaims(t *testing.T) {
	for _, hidden := range []bool{false, true} {
		for _, role := range []rbac.Role{rbac.RoleUser, rbac.RoleModerator, rbac.RoleAdmin} {
			p := testcaseProblem(hidden)
			p.Track = contenttrack.BeyondLeetcode
			uc := NewGetTestCaseUseCase(&accessMatrixProblemRepository{problem: p}, &accessMatrixTestCaseRepository{})
			got, err := uc.Execute(context.Background(), testcaseClaims(role, "owner"), dto.ProblemIDRequest{ID: 42})
			if role == rbac.RoleUser {
				if !errors.Is(err, domain.ErrProblemNotFound) {
					t.Fatal(err)
				}
			} else if err != nil || got.TestCount != 2 {
				t.Fatalf("staff inspection: %v", err)
			}
		}
	}
}
