package problem

import (
	"context"
	"encoding/json"
	"go-judge-system/pkg/judge"
	pb "go-judge-system/pkg/pb/problem/v1"
	"go-judge-system/workers/judge/internal/application/port/outbound"
	"time"
)

type References struct{ Client pb.ReferenceExecutionClient }

var _ outbound.ReferenceAuthority = References{}

func (r References) Claim(ctx context.Context) (*outbound.ReferenceClaim, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	claim, err := r.Client.Claim(ctx, &pb.ReferenceClaimRequest{})
	if err != nil || claim == nil {
		return nil, judge.ErrReference
	}
	if len(claim.BindingJson) == 0 && claim.BindingSha256 == "" && claim.DownloadUrl == "" && claim.Source == "" {
		return nil, nil
	}
	var b judge.ReferenceBinding
	if json.Unmarshal(claim.BindingJson, &b) != nil {
		return nil, judge.ErrReference
	}
	return &outbound.ReferenceClaim{Binding: b, BindingSHA256: claim.BindingSha256, Source: claim.Source, DownloadURL: claim.DownloadUrl}, nil
}
func verdict(out judge.ReferenceOutcome) *pb.ReferenceVerdict {
	return &pb.ReferenceVerdict{AttemptId: out.AttemptID, BindingSha256: out.BindingSHA256, Status: out.Status, Cases: out.Cases}
}
func (r References) Seal(ctx context.Context, out judge.ReferenceOutcome) error {
	result, err := r.Client.Seal(ctx, verdict(out))
	if err != nil || !result.GetConfirmed() {
		return judge.ErrReference
	}
	return nil
}
func (r References) Confirm(ctx context.Context, out judge.ReferenceOutcome) (bool, error) {
	result, err := r.Client.Confirm(ctx, verdict(out))
	if err != nil {
		return false, judge.ErrReference
	}
	return result.GetConfirmed(), nil
}
