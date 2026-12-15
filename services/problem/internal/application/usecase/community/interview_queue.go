package community

import (
	"context"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/problem/internal/domain"
	d "go-judge-system/services/problem/internal/domain/reviewlifecycle"
)

type Interview struct {
	ReviewID, RevisionID, Title, Statement, Input, Output, Difficulty, Track string
	Companies                                                                []string
	TimeLimit                                                                float64
	MemoryLimit                                                              int
	CanClaim, CanDecide                                                      bool
}
type InterviewReader interface {
	ReadInterviews(context.Context, string, string, int) ([]Interview, error)
}

func Interviews(ctx context.Context, reader InterviewReader, actor Actor, after string) ([]Interview, string, error) {
	if err := actor.validate(); err != nil {
		return nil, "", err
	}
	if !actor.Role.AtLeast(rbac.RoleModerator) {
		return nil, "", domain.ErrPermissionDenied
	}
	if after != "" && !validID(after) {
		return nil, "", d.ErrInvalid
	}
	if reader == nil {
		return nil, "", d.ErrUnavailable
	}
	const limit = 10
	rows, err := reader.ReadInterviews(ctx, actor.ID, after, limit+1)
	if err != nil {
		return nil, "", operationError(ctx, err)
	}
	if len(rows) > limit {
		return rows[:limit], rows[limit-1].ReviewID, nil
	}
	return rows, "", nil
}
