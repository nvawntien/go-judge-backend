package reminder

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
)

type reevaluationStub struct {
	decisionSink
	reserved int
	deny     bool
}

func (s *reevaluationStub) ReserveReevaluation(_ context.Context, d entity.ReminderDecision) error {
	if !sameDecision(s.decision, d) {
		return domain.ErrConflict
	}
	s.reserved++
	if s.deny {
		return domain.ErrDeadline
	}
	return nil
}

func TestReevaluationRequiresObservedDeferredDecisionAndOriginalWorker(t *testing.T) {
	for _, mode := range []string{"deferred", "lost grant", "unknown", "already granted", "backoff", "other worker"} {
		t.Run(mode, func(t *testing.T) {
			fact := logicalFixture()
			id, _ := InAppDeliveryID(fact)
			f := entity.Fence{DeliveryID: id, AttemptID: uuid.New(), OwnerID: uuid.New(), Generation: 1}
			store := &reevaluationStub{deny: mode == "backoff"}
			store.f = f
			calls, auth := 0, 0
			authority := authorityDouble{
				resolve: func(_ context.Context, b entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
					calls++
					if seal || b.Fence != f {
						t.Fatal("changed attempt")
					}
					if mode == "unknown" {
						return unknown(b), nil
					}
					if mode == "already granted" || calls == 2 {
						return granted(b, 2), nil
					}
					return deferred(b, 1), nil
				},
				authorize: func(_ context.Context, b entity.ReminderBinding) (entity.AttemptState, error) {
					auth++
					if b.Fence != f || store.reserved != 1 {
						t.Fatal("not reserved")
					}
					if mode == "lost grant" {
						return entity.AttemptState{}, domain.ErrUnavailable
					}
					return granted(b, 2), nil
				}}
			worker := f.OwnerID
			if mode == "other worker" {
				worker = uuid.New()
			}
			got, err := NewAttemptRecovery(authority).ReevaluateInApp(t.Context(), store, fact, f, worker)
			switch mode {
			case "other worker":
				if err != domain.ErrStaleFence || calls+auth != 0 {
					t.Fatal("worker takeover")
				}
			case "backoff":
				if err != domain.ErrDeadline || auth != 0 || calls != 1 {
					t.Fatal("ignored backoff")
				}
			case "unknown", "already granted":
				if err != nil || auth != 0 || calls != 1 || store.reserved != 0 || !sameDecision(got.Decision, store.decision) {
					t.Fatal("reevaluated without deferral")
				}
			default:
				if err != nil || auth != 1 || calls+auth > 3 || got.Decision.Revision != 2 || !sameDecision(got.Decision, store.decision) {
					t.Fatalf("reevaluation: %v", err)
				}
			}
		})
	}
}

type acknowledgementStub struct {
	fail  bool
	calls int
}

func (a *acknowledgementStub) AcknowledgeInApp(_ context.Context, s entity.AttemptState) error {
	a.calls++
	if a.fail {
		return errors.New("private database error")
	}
	if s.Outcome == nil || s.Outcome.OutcomeRevision != 11 {
		return domain.ErrConflict
	}
	return nil
}

func TestReportAndAcknowledgeRecoversLostLocalCommit(t *testing.T) {
	b, s := inAppFixture()
	primary := outcome(s, entity.EffectCommitted, 0)
	remote := clone(primary)
	remote.Outcome.OutcomeRevision = 11
	remote.Outcome.ContestCommittedAt = primary.Outcome.RecordedAt.Add(time.Second)
	reports := 0
	r := NewInAppRecovery(inAppStoreDouble{recover: func(context.Context, entity.Fence) (entity.AttemptState, error) { return primary, nil }}, authorityDouble{
		report: func(context.Context, entity.OutcomeEvidence) (entity.AttemptState, error) {
			reports++
			return entity.AttemptState{}, domain.ErrUnavailable
		},
		resolve: func(_ context.Context, got entity.ReminderBinding, seal bool) (entity.AttemptState, error) {
			if seal || got != b {
				t.Fatal("changed binding")
			}
			return remote, nil
		}})
	sink := &acknowledgementStub{fail: true}
	got, pending, err := r.ReportAndAcknowledge(t.Context(), sink, b, s)
	if err != domain.ErrUnavailable || !pending || got.Outcome != nil || sink.calls != 1 {
		t.Fatalf("uncertain acknowledgement: %v", err)
	}
	primary = remote
	sink.fail = false
	got, pending, err = r.ReportAndAcknowledge(t.Context(), sink, b, s)
	if err != nil || pending || reports != 1 || !sameOutcome(*got.Outcome, *remote.Outcome) {
		t.Fatalf("recovery: %v reports=%d", err, reports)
	}
	primary = s
	_, pending, err = r.ReportAndAcknowledge(t.Context(), sink, b, s)
	if err != nil || !pending || reports != 1 {
		t.Fatal("missing outcome reported")
	}
}
