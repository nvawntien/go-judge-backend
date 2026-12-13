package postgres

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	op "go-judge-system/services/submission/internal/domain/contestoperation"
)

func TestContestOperationDecodeFailsClosedOnPartialEvidence(t *testing.T) {
	d := contestOperationDAO{OperationID: uuid.NewString(), ContestID: uuid.NewString(), UserID: uuid.NewString(), ProblemID: 42, SubmissionID: 101, RequestHash: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", AttemptID: uuid.NewString(), Username: "fixture", PreparedAt: time.Now().UTC(), State: op.Prepared}
	prepared, err := contestOperationEntity(d)
	if err != nil {
		t.Fatal("prepare must not need hidden metadata", err)
	}
	a := op.Admission{Binding: prepared.Binding, RegistrationID: uuid.NewString(), ScheduleRevision: 3, AdmittedAt: time.Date(2026, 12, 11, 0, 0, 0, 123456789, time.UTC)}
	d.Admission, _ = json.Marshal(a)
	if _, err := contestOperationEntity(d); err != op.ErrUnavailable {
		t.Fatal("PREPARED exposed committed admission")
	}
	d.State = op.Committed
	if _, err := contestOperationEntity(d); err != op.ErrUnavailable {
		t.Fatal("COMMITTED missing authoritative metadata accepted")
	}
	d.ProblemTitle, d.ProblemSlug = "owning title", "owning-slug"
	decoded, err := contestOperationEntity(d)
	if err != nil || !decoded.Admission.Equal(a) {
		t.Fatal("valid committed evidence lost")
	}
	a.SubmissionID++
	d.Admission, _ = json.Marshal(a)
	if _, err := contestOperationEntity(d); err != op.ErrUnavailable {
		t.Fatal("foreign submission binding accepted")
	}
}

func TestContestRepositoryRequiresOwningTransactionAndBoundsBeforeIO(t *testing.T) {
	r := NewContestOperationRepository(nil)
	if _, err := r.Lock(context.Background(), uuid.NewString()); err != op.ErrUnavailable {
		t.Fatal("missing transaction not rejected")
	}
	if _, err := r.ResolveBatch(context.Background(), make([]op.Binding, 101)); err != op.ErrInvalid {
		t.Fatal("oversized lookup reached IO")
	}
	if _, err := r.ReconcileBatch(context.Background(), uuid.NewString(), nil); err != op.ErrInvalid {
		t.Fatal("empty evidence reached IO")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.Get(ctx, uuid.NewString()); err != context.Canceled {
		t.Fatal("cancelled lookup reached IO")
	}
}
