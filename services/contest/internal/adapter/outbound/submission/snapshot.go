package submission

import (
	"context"
	"github.com/google/uuid"
	pb "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/contest/internal/application"
	d "go-judge-system/services/contest/internal/domain"
	"google.golang.org/protobuf/types/known/timestamppb"
	"time"
)

type Client struct{ RPC pb.SubmissionAuthorityClient }

func (c Client) Reconcile(ctx context.Context, id string, admissions []d.Admission) (d.ReconciliationBatch, error) {
	v, e := c.snapshot(ctx, uuid.NewString(), id, admissions, false)
	return d.ReconciliationBatch{SnapshotID: v.SnapshotID, Complete: v.Complete, Operations: v.Operations}, e
}
func (c Client) FinalizationSnapshot(ctx context.Context, request, id string, admissions []d.Admission) (d.FinalizationSnapshot, error) {
	return c.snapshot(ctx, request, id, admissions, true)
}
func (c Client) snapshot(ctx context.Context, request, id string, admissions []d.Admission, final bool) (d.FinalizationSnapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req := &pb.Manifest{RequestId: request, ContestId: id, Final: final}
	for _, a := range admissions {
		b := a.Binding
		req.Admissions = append(req.Admissions, &pb.Admission{Binding: &pb.SubmissionBinding{ContestId: b.ContestID, OperationId: b.OperationID, UserId: b.UserID, ProblemId: b.ProblemID, SubmissionId: b.SubmissionID}, RegistrationId: a.RegistrationID, Revision: a.ScheduleRevision, AdmittedAt: timestamppb.New(a.AdmittedAt)})
	}
	v, err := c.RPC.Snapshot(ctx, req)
	if err != nil || v == nil || v.RequestId != request || v.ContestId != id {
		return d.FinalizationSnapshot{}, application.ErrUnavailable
	}
	out := d.FinalizationSnapshot{ContestID: id, RequestID: request, SnapshotID: v.SnapshotId, Complete: v.Complete}
	if !v.Complete {
		return out, nil
	}
	if v.Cutoff.CheckValid() != nil {
		return d.FinalizationSnapshot{}, application.ErrUnavailable
	}
	out.Cutoff = v.Cutoff.AsTime()
	for _, row := range v.Operations {
		b := row.GetBinding()
		if b == nil {
			return d.FinalizationSnapshot{}, application.ErrUnavailable
		}
		x := d.ReconciledOperation{Binding: d.AdmissionBinding{ContestID: b.ContestId, OperationID: b.OperationId, ProblemID: b.ProblemId, UserID: b.UserId, SubmissionID: b.SubmissionId}, Status: row.State, FenceID: row.FenceId}
		if row.State == "COMMITTED" {
			if row.AdmittedAt.CheckValid() != nil {
				return d.FinalizationSnapshot{}, application.ErrUnavailable
			}
			x.Submission = &d.StandingSubmission{SubmissionID: b.SubmissionId, ProblemID: b.ProblemId, UserID: b.UserId, AdmittedAt: row.AdmittedAt.AsTime(), AttemptID: row.AttemptId, AttemptRevision: row.AttemptRevision, Verdict: row.Verdict}
		}
		out.Operations = append(out.Operations, x)
	}
	return out, nil
}
