package reminder

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type firstAttemptStub struct {
	f       entity.Fence
	created bool
	err     error
}

func (s firstAttemptStub) AdmitFirst(context.Context, LogicalReminder, uuid.UUID) (entity.Fence, bool, error) {
	return s.f, s.created, s.err
}

func TestBeginInAppObservesOriginalAttemptAfterRestart(t *testing.T) {
	fact := logicalFixture()
	plan, _ := PlanLogicalReminder(fact, fact.Fact.OccurredAt)
	f := entity.Fence{DeliveryID: plan.Effects[0].TargetID, AttemptID: uuid.New(), OwnerID: uuid.New(), Generation: 1}
	authorizations, observations := 0, 0
	var original entity.ReminderBinding
	authority := authorityDouble{
		authorize: func(_ context.Context, b entity.ReminderBinding) (entity.AttemptState, error) {
			authorizations++
			if b.Fence != f || b.Channel != entity.InApp || b.StartsAt != fact.StartsAt {
				t.Fatal("changed durable identity")
			}
			original = b
			return entity.AttemptState{}, domain.ErrUnavailable
		},
		resolve: func(_ context.Context, b entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
			observations++
			if b != original || seal {
				t.Fatal("replacement or seal")
			}
			return unknown(b), nil
		}}
	for _, fresh := range []bool{true, false} {
		owner := f.OwnerID
		if !fresh {
			owner = uuid.New()
		}
		got, err := NewAttemptRecovery(authority).BeginInApp(t.Context(), firstAttemptStub{f, fresh, nil}, fact, owner)
		if err != nil || got.Decision.Decision != entity.DecisionUnknown || got.Decision.Binding.Fence != f {
			t.Fatalf("unknown recovery: %v", err)
		}
	}
	if authorizations != 1 || observations != 2 {
		t.Fatalf("authorize=%d observe=%d", authorizations, observations)
	}
}

func TestBeginInAppRejectsUncertainOrUnboundAdmission(t *testing.T) {
	fact := logicalFixture()
	plan, _ := PlanLogicalReminder(fact, fact.Fact.OccurredAt)
	f := entity.Fence{DeliveryID: plan.Effects[0].TargetID, AttemptID: uuid.New(), OwnerID: uuid.New(), Generation: 1}
	r := NewAttemptRecovery(authorityDouble{})
	if _, err := r.BeginInApp(t.Context(), firstAttemptStub{f, true, errors.New("secret")}, fact, f.OwnerID); err != domain.ErrUnavailable {
		t.Fatal(err)
	}
	for _, change := range []func(*entity.Fence){
		func(v *entity.Fence) { v.Generation++ }, func(v *entity.Fence) { v.AttemptID = uuid.Nil },
		func(v *entity.Fence) { v.OwnerID = uuid.New() }, func(v *entity.Fence) { v.DeliveryID = plan.Effects[1].TargetID },
	} {
		bad := f
		change(&bad)
		if _, err := r.BeginInApp(t.Context(), firstAttemptStub{bad, true, nil}, fact, f.OwnerID); err != domain.ErrConflict {
			t.Fatal(err)
		}
	}
}
