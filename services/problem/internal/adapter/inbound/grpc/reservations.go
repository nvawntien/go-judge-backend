package grpc

import (
	"context"
	"crypto/tls"
	"go-judge-system/pkg/auth"
	shared "go-judge-system/pkg/grpc"
	pb "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/pkg/rbac"
	d "go-judge-system/services/problem/internal/domain/contestreservation"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
	"time"
)

type ReservationCommands interface {
	Reserve(context.Context, auth.Claims, d.Command) (d.Evidence, error)
	Reschedule(context.Context, auth.Claims, d.Command) (d.Evidence, error)
}
type reservations struct {
	pb.UnimplementedContestReservationsServer
	commands ReservationCommands
	caller   string
}

func NewReservationServer(address, caller string, trust *tls.Config, commands ReservationCommands) *Server {
	s := shared.NewServer(shared.WithServerTransportCredentials(credentials.NewTLS(trust)))
	pb.RegisterContestReservationsServer(s, &reservations{commands: commands, caller: caller})
	return &Server{ready: make(chan struct{}), server: s, address: address}
}
func (h *reservations) Confirm(ctx context.Context, v *pb.ReservationRequest) (*pb.ReservationEvidence, error) {
	p, ok := peer.FromContext(ctx)
	if !ok {
		return nil, status.Error(codes.Unauthenticated, "client certificate required")
	}
	info, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(info.State.VerifiedChains) == 0 || len(info.State.VerifiedChains[0]) == 0 {
		return nil, status.Error(codes.Unauthenticated, "verified client required")
	}
	leaf := info.State.VerifiedChains[0][0]
	if len(leaf.URIs) != 1 || leaf.URIs[0].String() != h.caller || !time.Now().Before(leaf.NotAfter) {
		return nil, status.Error(codes.PermissionDenied, "Contest workload required")
	}
	if v == nil || !d.ValidUUID(v.AdminId) || v.StartsAt.CheckValid() != nil || v.EndsAt.CheckValid() != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid reservation")
	}
	cmd := d.Command{Kind: d.Reserve, OperationID: v.OperationId, ContestID: v.ContestId, ExpectedRevision: v.ExpectedRevision, ProblemIDs: v.ProblemIds, StartsAt: v.StartsAt.AsTime(), EndsAt: v.EndsAt.AsTime()}
	apply := h.commands.Reserve
	if cmd.ExpectedRevision > 0 {
		cmd.Kind = d.Reschedule
		apply = h.commands.Reschedule
	}
	// Confirm is an Admin-only delegation from the authenticated Contest service.
	e, err := apply(ctx, auth.Claims{UserID: v.AdminId, Role: rbac.RoleAdmin}, cmd)
	if err != nil {
		return nil, status.Error(codes.FailedPrecondition, "reservation not confirmed")
	}
	return &pb.ReservationEvidence{ContestId: e.ContestID, OperationId: e.OperationID, Revision: e.Revision, ConfirmedProblemIds: e.ConfirmedProblemIDs, StartsAt: timestamppb.New(e.StartsAt), EndsAt: timestamppb.New(e.EndsAt)}, nil
}
