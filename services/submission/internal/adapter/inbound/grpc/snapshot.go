package grpc

import (
	"context"
	pb "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/submission/internal/application/usecase/contest"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
	"strings"
)

type Snapshots struct {
	pb.UnimplementedSubmissionAuthorityServer
	Live  *contest.Operations
	Final *contest.FinalizationSnapshots
}

func (s *Snapshots) Snapshot(ctx context.Context, v *pb.Manifest) (*pb.JudgingSnapshot, error) {
	admissions := make([]op.Admission, len(v.Admissions))
	bindings := make([]op.Binding, len(v.Admissions))
	for i, a := range v.Admissions {
		b := a.GetBinding()
		if b == nil || b.ContestId != v.ContestId || a.AdmittedAt.CheckValid() != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid manifest")
		}
		bindings[i] = op.Binding{OperationID: b.OperationId, ContestID: b.ContestId, ProblemID: b.ProblemId, SubmissionID: b.SubmissionId, UserID: b.UserId}
		admissions[i] = op.Admission{Binding: bindings[i], RegistrationID: a.RegistrationId, ScheduleRevision: a.Revision, AdmittedAt: a.AdmittedAt.AsTime()}
		if admissions[i].Validate(bindings[i]) != nil {
			return nil, status.Error(codes.InvalidArgument, "invalid admission")
		}
	}
	out := &pb.JudgingSnapshot{RequestId: v.RequestId, ContestId: v.ContestId}
	if v.Final {
		r, err := s.Final.FinalizationSnapshot(ctx, v.RequestId, v.ContestId, admissions)
		if err != nil {
			return nil, status.Error(codes.Unavailable, "snapshot unavailable")
		}
		if !r.Complete {
			return out, nil
		}
		out.SnapshotId = r.SnapshotID
		out.Cutoff = timestamppb.New(r.Cutoff)
		for _, x := range r.Operations {
			out.Operations = append(out.Operations, operation(x.Snapshot, x.FenceID))
		}
	} else {
		r, err := s.Live.ReconcileBatch(ctx, v.RequestId, bindings)
		if err != nil {
			return nil, status.Error(codes.Unavailable, "reconciliation unavailable")
		}
		out.SnapshotId = r.EvidenceID
		out.Cutoff = timestamppb.New(r.ObservedAt)
		for _, x := range r.Items {
			out.Operations = append(out.Operations, operation(x, ""))
		}
	}
	out.Complete = true
	return out, nil
}
func operation(x op.Snapshot, fence string) *pb.Operation {
	row := &pb.Operation{Binding: &pb.SubmissionBinding{ContestId: x.ContestID, OperationId: x.OperationID, UserId: x.UserID, SubmissionId: x.SubmissionID, ProblemId: x.ProblemID}, State: string(x.State), AttemptId: x.AttemptID, AttemptRevision: x.AttemptRevision, Verdict: strings.ToLower(string(x.Verdict)), FenceId: fence}
	if x.Admission != nil {
		row.AdmittedAt = timestamppb.New(x.Admission.AdmittedAt)
	}
	return row
}
