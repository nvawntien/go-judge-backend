package grpc

import (
	"context"
	pb "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/auth/internal/application/usecase/membership"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"time"
)

type PremiumAuthority struct {
	pb.UnimplementedPremiumAuthorityServer
	Read membership.Authority
}

func (s *PremiumAuthority) Check(ctx context.Context, q *pb.PremiumCheck) (*pb.PremiumDecision, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	yes, err := s.Read.Check(ctx, q.GetUserId(), q.GetTermId(), q.GetNotice(), time.UnixMicro(q.GetExpiresUnixMicros()).UTC())
	if err != nil {
		return nil, status.Error(codes.Unavailable, "membership authority unavailable")
	}
	return &pb.PremiumDecision{Allowed: yes}, nil
}
