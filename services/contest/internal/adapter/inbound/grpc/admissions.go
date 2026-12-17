package grpc

import (
	"context"
	"errors"
	pb "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Admissions struct {
	pb.UnimplementedAdmissionAuthorityServer
	Authority *application.Admissions
}

func binding(v *pb.SubmissionBinding) domain.AdmissionBinding {
	return domain.AdmissionBinding{OperationID: v.GetOperationId(), ContestID: v.GetContestId(), ProblemID: v.GetProblemId(), SubmissionID: v.GetSubmissionId(), UserID: v.GetUserId()}
}
func (s *Admissions) Admit(ctx context.Context, v *pb.SubmissionBinding) (*pb.Admission, error) {
	a, e := s.Authority.Admit(ctx, application.SubmissionAdmissionCaller, binding(v))
	if errors.Is(e, application.ErrConflict) {
		return nil, status.Error(codes.PermissionDenied, "admission denied")
	}
	if e != nil {
		return nil, status.Error(codes.Unavailable, "admission unavailable")
	}
	return &pb.Admission{Binding: v, RegistrationId: a.RegistrationID, Revision: a.ScheduleRevision, AdmittedAt: timestamppb.New(a.AdmittedAt)}, nil
}
func (s *Admissions) Verify(ctx context.Context, v *pb.Admission) (*emptypb.Empty, error) {
	a, e := s.Authority.Resolve(ctx, application.ProblemVerificationCaller, binding(v.GetBinding()))
	if e != nil {
		return nil, status.Error(codes.Unavailable, "verification unavailable")
	}
	if a == nil || v.GetAdmittedAt().CheckValid() != nil || a.ScheduleRevision != v.Revision || a.RegistrationID != v.RegistrationId || !a.AdmittedAt.Equal(v.AdmittedAt.AsTime()) {
		return nil, status.Error(codes.PermissionDenied, "admission mismatch")
	}
	return &emptypb.Empty{}, nil
}
