package grpc

import (
	"context"
	"errors"
	pb "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Statements struct {
	pb.UnimplementedStatementAuthorityServer
	Authority *application.Statements
}

func (s *Statements) Authorize(ctx context.Context, r *pb.StatementRequest) (*pb.StatementAccess, error) {
	binding := domain.StatementBinding{ContestID: r.GetContestId(), UserID: r.GetUserId(), ProblemID: r.GetProblemId()}
	a, err := s.Authority.AuthorizeStatement(ctx, application.ProblemStatementCaller, binding)
	if errors.Is(err, application.ErrForbidden) || errors.Is(err, application.ErrNotFound) {
		return nil, status.Error(codes.PermissionDenied, "statement denied")
	}
	if err != nil || a.Binding != binding || a.AccessExpiresAt != nil {
		return nil, status.Error(codes.Unavailable, "statement authority unavailable")
	}
	return &pb.StatementAccess{Binding: r, Revision: a.ScheduleRevision, RegistrationId: a.RegistrationID, Policy: a.Policy, StartsAt: timestamppb.New(a.StartsAt), EndsAt: timestamppb.New(a.ContestEndsAt), ObservedAt: timestamppb.New(a.ObservedAt)}, nil
}
