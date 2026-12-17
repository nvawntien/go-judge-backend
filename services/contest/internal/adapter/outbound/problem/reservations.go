package problem

import (
	"context"
	"go-judge-system/pkg/auth"
	shared "go-judge-system/pkg/grpc"
	pb "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/pkg/rbac"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/protobuf/types/known/timestamppb"
	"time"
)

type Reservations struct{ client pb.ContestReservationsClient }

func Connect(address, dir string) (*Reservations, func(), error) {
	cfg, err := shared.WorkloadTLS(dir, false)
	if err != nil {
		return nil, nil, err
	}
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(credentials.NewTLS(cfg)))
	if err != nil {
		return nil, nil, err
	}
	return &Reservations{pb.NewContestReservationsClient(conn)}, func() { conn.Close() }, nil
}
func (r *Reservations) Reserve(ctx context.Context, id string, in domain.Intent, actor auth.Claims) (domain.ReservationEvidence, error) {
	if actor.Role != rbac.RoleAdmin || !domain.IsCanonicalUUID(actor.UserID) {
		return domain.ReservationEvidence{}, application.ErrForbidden
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	s := in.Schedule
	v, err := r.client.Confirm(ctx, &pb.ReservationRequest{AdminId: actor.UserID, OperationId: in.OperationID, ContestId: id, ExpectedRevision: s.Revision - 1, StartsAt: timestamppb.New(s.StartsAt), EndsAt: timestamppb.New(s.EndsAt), ProblemIds: s.ProblemIDs})
	if err != nil || v == nil || v.StartsAt.CheckValid() != nil || v.EndsAt.CheckValid() != nil || v.OperationId != in.OperationID || v.ContestId != id {
		return domain.ReservationEvidence{}, application.ErrUnavailable
	}
	return domain.ReservationEvidence{OperationID: v.OperationId, ContestID: v.ContestId, Revision: v.Revision, StartsAt: v.StartsAt.AsTime(), EndsAt: v.EndsAt.AsTime(), ConfirmedProblemIDs: v.ConfirmedProblemIds}, nil
}
