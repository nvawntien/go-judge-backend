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

func (s firstAttemptStub) CheckInAppBinding(_ context.Context, _ LogicalReminder, b entity.ReminderBinding) error {
	if b.Fence != s.f {
		return domain.ErrStaleFence
	}
	return s.err
}
func (s firstAttemptStub) StoreDecisionCAS(_ context.Context, f entity.Fence, d entity.ReminderDecision) error {
	if f != s.f || d.Binding.Fence != f {
		return domain.ErrStaleFence
	}
	return s.err
}

type decisionSink struct {
	firstAttemptStub
	decision entity.ReminderDecision
	fail     bool
}

func (s *decisionSink) StoreDecisionCAS(ctx context.Context, f entity.Fence, d entity.ReminderDecision) error {
	if err := s.firstAttemptStub.StoreDecisionCAS(ctx, f, d); err != nil {
		return err
	}
	if s.fail {
		return errors.New("private commit diagnostic")
	}
	s.decision = d
	return nil
}

func TestRecoverInAppSealAndLostReply(t *testing.T) {
	for _, mode := range []string{"closed", "grant won", "unknown", "lost local commit", "stale fence", "changed alias"} {
		t.Run(mode, func(t *testing.T) {
			fact := logicalFixture()
			id, _ := InAppDeliveryID(fact)
			f := entity.Fence{DeliveryID: id, AttemptID: uuid.New(), OwnerID: uuid.New(), Generation: 1}
			store := &decisionSink{firstAttemptStub: firstAttemptStub{f: f}, fail: mode == "lost local commit"}
			calls := 0
			r := NewAttemptRecovery(authorityDouble{resolve: func(_ context.Context, b entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
				calls++
				if b.Fence != f || seal != (calls == 1) {
					t.Fatal("changed fence or repeated seal")
				}
				if calls == 1 {
					return entity.AttemptState{}, domain.ErrUnavailable
				}
				switch mode {
				case "grant won":
					return granted(b, 2), nil
				case "unknown":
					return unknown(b), nil
				default:
					s := deferred(b, 2)
					s.Decision.Decision = entity.DecisionClosed
					s.Decision.Category = entity.Sealed
					return s, nil
				}
			}})
			if mode == "stale fence" {
				f.OwnerID = uuid.New()
			}
			if mode == "changed alias" {
				fact.ScheduleRevision++
			}
			got, err := r.RecoverInApp(t.Context(), store, fact, f, true)
			switch mode {
			case "changed alias", "stale fence":
				if err == nil || calls != 0 {
					t.Fatalf("unbound seal: %v", err)
				}
			case "lost local commit":
				if err != domain.ErrUnavailable || got.Decision.Revision != 0 {
					t.Fatalf("published uncertain result: %v", err)
				}
			default:
				want := entity.DecisionClosed
				if mode == "grant won" {
					want = entity.DecisionGranted
				}
				if mode == "unknown" {
					want = entity.DecisionUnknown
				}
				if err != nil || calls != 2 || got.Decision.Decision != want || !sameDecision(got.Decision, store.decision) {
					t.Fatalf("seal recovery: %v", err)
				}
			}
		})
	}
}
