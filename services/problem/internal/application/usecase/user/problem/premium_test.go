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
