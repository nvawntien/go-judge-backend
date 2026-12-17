package grpc

import (
	"context"
	pb "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/problem/internal/domain"
	d "go-judge-system/services/problem/internal/domain/contestreservation"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Statements struct{ Client pb.StatementAuthorityClient }

func (s Statements) AuthorizeStatement(ctx context.Context, q d.StatementRequest) (d.StatementAccess, error) {
	req := &pb.StatementRequest{ContestId: q.ContestID, UserId: q.UserID, ProblemId: q.ProblemID}
	a, err := s.Client.Authorize(ctx, req)
	if status.Code(err) == codes.PermissionDenied {
		return d.StatementAccess{}, domain.ErrPermissionDenied
	}
	if err != nil || a == nil || !proto.Equal(a.Binding, req) || a.StartsAt.CheckValid() != nil || a.EndsAt.CheckValid() != nil || a.ObservedAt.CheckValid() != nil {
		return d.StatementAccess{}, d.ErrStatementUnavailable
	}
	return d.StatementAccess{StatementRequest: q, ScheduleRevision: a.Revision, RegistrationID: a.RegistrationId, Policy: a.Policy, StartsAt: a.StartsAt.AsTime(), EndsAt: a.EndsAt.AsTime(), EvaluatedAt: a.ObservedAt.AsTime()}, nil
}

type AdmissionVerifier struct{ Client pb.AdmissionAuthorityClient }

func (a AdmissionVerifier) AuthorizeAdmission(ctx context.Context, v d.Admission) error {
	_, err := a.Client.Verify(ctx, &pb.Admission{Binding: &pb.SubmissionBinding{ContestId: v.ContestID, UserId: v.UserID, SubmissionId: v.SubmissionID, ProblemId: v.ProblemID, OperationId: v.OperationID}, Revision: v.ScheduleRevision, RegistrationId: v.RegistrationID, AdmittedAt: timestamppb.New(v.AdmittedAt)})
	return err
}
