package auth

import (
	"context"
	pb "go-judge-system/pkg/pb/auth/v1"
	"go-judge-system/services/contest/internal/application"
	d "go-judge-system/services/contest/internal/domain"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

type Accounts struct{ Client pb.RatingAccountsClient }

func (a Accounts) Visible(ctx context.Context, id string) (bool, error) {
	v, e := a.Client.Visible(ctx, &pb.VisibilityRequest{UserId: id})
	if e != nil || v == nil {
		return false, application.ErrUnavailable
	}
	return v.Visible, nil
}
func (a Accounts) Snapshot(ctx context.Context, q d.RatingEligibilityRequest) (d.RatingAccountEvidence, error) {
	req := &pb.RatingScope{ContestId: q.ContestID, SnapshotId: q.SnapshotID, RatingInputId: q.RatingInputID, Cutoff: timestamppb.New(q.Cutoff), Participants: q.Participants}
	r, e := a.Client.Snapshot(ctx, req)
	if e != nil || r == nil || !proto.Equal(r.Scope, req) || r.CoverageStartedAt.CheckValid() != nil {
		return d.RatingAccountEvidence{}, application.ErrUnavailable
	}
	result := d.RatingAccountEvidence{ID: r.Id, Request: q, CoverageStartedAt: r.CoverageStartedAt.AsTime(), AccountsComplete: r.AccountsComplete, Accounts: []d.RatingAccountProof{}}
	for _, x := range r.Accounts {
		if x == nil {
			return d.RatingAccountEvidence{}, application.ErrUnavailable
		}
		proof := d.RatingAccountProof{UserID: x.UserId, Known: x.Known, Present: x.Present, Active: x.Active, Suspended: x.Suspended, Revision: x.Revision}
		if x.EffectiveAt != nil {
			if x.EffectiveAt.CheckValid() != nil {
				return d.RatingAccountEvidence{}, application.ErrUnavailable
			}
			at := x.EffectiveAt.AsTime()
			proof.EffectiveAt = &at
		}
		result.Accounts = append(result.Accounts, proof)
	}
	return result, nil
}
