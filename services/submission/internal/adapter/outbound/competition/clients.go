package competition

import (
	"context"
	"go-judge-system/pkg/contenttrack"
	pb "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/submission/internal/application/dto"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Clients struct {
	Contest pb.AdmissionAuthorityClient
	Problem pb.ReservedProblemClient
}

func binding(v op.Binding) *pb.SubmissionBinding {
	return &pb.SubmissionBinding{ContestId: v.ContestID, UserId: v.UserID, SubmissionId: v.SubmissionID, ProblemId: v.ProblemID, OperationId: v.OperationID}
}
func (c Clients) AdmitSubmission(ctx context.Context, v op.Binding) (op.Admission, error) {
	req := binding(v)
	a, e := c.Contest.Admit(ctx, req)
	if status.Code(e) == codes.PermissionDenied {
		return op.Admission{}, op.ErrUnauthorized
	}
	if e != nil || a == nil || !proto.Equal(a.Binding, req) || a.AdmittedAt.CheckValid() != nil {
		return op.Admission{}, op.ErrUnavailable
	}
	result := op.Admission{Binding: v, RegistrationID: a.RegistrationId, ScheduleRevision: a.Revision, AdmittedAt: a.AdmittedAt.AsTime()}
	return result, result.Validate(v)
}
func (c Clients) GetContestProblem(ctx context.Context, b op.Binding, v op.Admission) (dto.ProblemMetadata, error) {
	if v.Validate(b) != nil {
		return dto.ProblemMetadata{}, op.ErrInvalid
	}
	m, e := c.Problem.Metadata(ctx, &pb.Admission{Binding: binding(b), RegistrationId: v.RegistrationID, Revision: v.ScheduleRevision, AdmittedAt: timestamppb.New(v.AdmittedAt)})
	if e != nil || m == nil || m.ProblemId != b.ProblemID {
		return dto.ProblemMetadata{}, op.ErrUnavailable
	}
	return dto.ProblemMetadata{ID: m.ProblemId, Title: m.Title, Slug: m.Slug, Track: contenttrack.Track(m.Track), TimeLimit: m.TimeLimit, MemoryLimit: int(m.MemoryLimit)}, nil
}
