package grpc

import (
	"context"
	"encoding/json"
	"go-judge-system/pkg/judge"
	pb "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/services/problem/internal/application/usecase/community"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// Registered only behind the private workload ACL.
type ReferenceServer struct {
	pb.UnimplementedReferenceExecutionServer
	UseCase community.ReferenceExecution
}

var referenceUnavailable = status.Error(codes.Unavailable, "reference unavailable")

func (s ReferenceServer) Claim(ctx context.Context, _ *pb.ReferenceClaimRequest) (*pb.ReferenceClaim, error) {
	work, url, err := s.UseCase.Claim(ctx)
	if err != nil {
		return nil, referenceUnavailable
	}
	if work == nil {
		return &pb.ReferenceClaim{}, nil
	}
	raw, err := json.Marshal(work.Binding)
	if err != nil {
		return nil, referenceUnavailable
	}
	return &pb.ReferenceClaim{BindingJson: raw, BindingSha256: work.Digest, Source: work.Source, DownloadUrl: url}, nil
}
func referenceVerdict(v *pb.ReferenceVerdict) judge.ReferenceOutcome {
	return judge.ReferenceOutcome{AttemptID: v.GetAttemptId(), BindingSHA256: v.GetBindingSha256(), Status: v.GetStatus(), Cases: v.GetCases()}
}
func (s ReferenceServer) Seal(ctx context.Context, v *pb.ReferenceVerdict) (*pb.ReferenceConfirmation, error) {
	if err := s.UseCase.Seal(ctx, referenceVerdict(v)); err != nil {
		return nil, referenceUnavailable
	}
	return &pb.ReferenceConfirmation{Confirmed: true}, nil
}
func (s ReferenceServer) Confirm(ctx context.Context, v *pb.ReferenceVerdict) (*pb.ReferenceConfirmation, error) {
	ok, err := s.UseCase.Confirm(ctx, referenceVerdict(v))
	if err != nil {
		return nil, referenceUnavailable
	}
	return &pb.ReferenceConfirmation{Confirmed: ok}, nil
}
