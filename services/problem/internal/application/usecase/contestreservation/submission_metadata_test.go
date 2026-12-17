package contestreservation

import (
	"context"
	"errors"
	"testing"
	"time"

	"go-judge-system/services/problem/internal/domain"
	reservation "go-judge-system/services/problem/internal/domain/contestreservation"
)

type metadataRepository struct {
	calls              int
	bound              reservation.Admission
	cancelAfterSuccess context.CancelFunc
}

func (r *metadataRepository) GetSubmissionMetadata(_ context.Context, a reservation.Admission) (reservation.SubmissionMetadata, error) {
	r.calls++
	r.bound = a
	if r.cancelAfterSuccess != nil {
		r.cancelAfterSuccess()
	}
	return reservation.SubmissionMetadata{ID: a.ProblemID}, nil
}

type admissionAuthority struct {
	err      error
	bound    reservation.Admission
	deadline time.Time
}

func (a *admissionAuthority) AuthorizeAdmission(ctx context.Context, b reservation.Admission) error {
	a.bound = b
	a.deadline, _ = ctx.Deadline()
	return a.err
}
func TestContestMetadataRequiresTrustedAdmissionAuthority(t *testing.T) {
	admission := reservation.Admission{OperationID: "10000000-0000-0000-0000-000000000001", ContestID: "10000000-0000-0000-0000-000000000002", UserID: "10000000-0000-0000-0000-000000000003", RegistrationID: "10000000-0000-0000-0000-000000000006", SubmissionID: 43, ProblemID: 4, ScheduleRevision: 2, AdmittedAt: time.Date(2030, 1, 1, 0, 0, 0, 1, time.UTC)}
	repo := &metadataRepository{}
	if _, err := NewSubmissionMetadata(repo, nil).Execute(context.Background(), admission); !errors.Is(err, domain.ErrPermissionDenied) || repo.calls != 0 {
		t.Fatalf("%v", err)
	}
	authority := &admissionAuthority{err: domain.ErrPermissionDenied}
	uc := NewSubmissionMetadata(repo, authority)
	if _, err := uc.Execute(context.Background(), admission); !errors.Is(err, domain.ErrPermissionDenied) || repo.calls != 0 {
		t.Fatalf("%v", err)
	}
	invalid := admission
	invalid.UserID = ""
	if _, err := uc.Execute(context.Background(), invalid); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("%v", err)
	}
	authority.err = nil
	before := time.Now()
	if got, err := uc.Execute(context.Background(), admission); err != nil || got.ID != 4 || repo.calls != 1 || authority.bound != admission || repo.bound != admission {
		t.Fatalf("incomplete binding: %+v %v", got, err)
	}
	if authority.deadline.Before(before) || authority.deadline.After(time.Now().Add(2*time.Second)) {
		t.Fatal("unbounded admission authorization")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := uc.Execute(ctx, admission); !errors.Is(err, context.Canceled) || repo.calls != 1 {
		t.Fatalf("cancelled read reached repository: %v", err)
	}
}

func TestContestMetadataCancellationAfterRepositorySuccess(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	repo := &metadataRepository{cancelAfterSuccess: cancel}
	authority := &admissionAuthority{}
	uc := NewSubmissionMetadata(repo, authority)
	admission := reservation.Admission{OperationID: "10000000-0000-0000-0000-000000000001", ContestID: "10000000-0000-0000-0000-000000000002", UserID: "10000000-0000-0000-0000-000000000003", RegistrationID: "10000000-0000-0000-0000-000000000006", SubmissionID: 43, ProblemID: 4, ScheduleRevision: 2, AdmittedAt: time.Date(2030, 1, 1, 0, 0, 0, 1, time.UTC)}
	got, err := uc.Execute(ctx, admission)
	if !errors.Is(err, context.Canceled) || got.ID != 0 || repo.calls != 1 {
		t.Fatalf("result=%+v err=%v calls=%d", got, err, repo.calls)
	}
}
