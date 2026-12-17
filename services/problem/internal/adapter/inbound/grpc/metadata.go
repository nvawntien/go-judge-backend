package grpc

import (
	"context"
	pb "go-judge-system/pkg/pb/contest/v1"
	d "go-judge-system/services/problem/internal/domain/contestreservation"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type ReservedProblem struct {
	pb.UnimplementedReservedProblemServer
	Reader interface {
		Execute(context.Context, d.Admission) (d.SubmissionMetadata, error)
	}
}

func (s *ReservedProblem) Metadata(ctx context.Context, v *pb.Admission) (*pb.JudgingMetadata, error) {
	b := v.GetBinding()
	if b == nil || v.AdmittedAt.CheckValid() != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid admission")
	}
	m, err := s.Reader.Execute(ctx, d.Admission{OperationID: b.OperationId, ContestID: b.ContestId, UserID: b.UserId, SubmissionID: b.SubmissionId, ProblemID: b.ProblemId, RegistrationID: v.RegistrationId, AdmittedAt: v.AdmittedAt.AsTime(), ScheduleRevision: v.Revision})
	if err != nil {
		return nil, status.Error(codes.Unavailable, "metadata unavailable")
	}
	return &pb.JudgingMetadata{ProblemId: m.ID, Title: m.Title, Slug: m.Slug, Track: string(m.Track), TimeLimit: m.TimeLimit, MemoryLimit: m.MemoryLimit}, nil
}
