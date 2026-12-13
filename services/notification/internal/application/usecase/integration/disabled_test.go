package integration_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/application/port/outbound"
	"go-judge-system/services/notification/internal/application/usecase/integration"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
	"go-judge-system/services/notification/internal/testkit"
)

// These tripwires implement ports, not feature logic. Validation must never call
// them, including when a different dependency is missing.
type tripwire struct{}

func (*tripwire) ListOwned(context.Context, auth.Actor, int, int) (entity.Snapshot, error) {
	panic("unexpected inbox call")
}
func (*tripwire) CountUnread(context.Context, auth.Actor) (entity.Snapshot, error) {
	panic("unexpected inbox call")
}
func (*tripwire) MarkReadOwned(context.Context, auth.Actor, uuid.UUID) (entity.ReadState, error) {
	panic("unexpected inbox call")
}
func (*tripwire) Snapshot(context.Context, auth.Actor) (entity.Snapshot, error) {
	panic("unexpected revision call")
}
func (*tripwire) Claim(context.Context, uuid.UUID, time.Time) (entity.Fence, error) {
	panic("unexpected claim")
}
func (*tripwire) RenewCAS(context.Context, entity.Fence, time.Time) error {
	panic("unexpected renewal")
}
func (*tripwire) StoreDecisionCAS(context.Context, entity.Fence, entity.ReminderDecision) error {
	panic("unexpected decision write")
}
func (*tripwire) BeginLaunchCAS(context.Context, entity.Fence, time.Time) error {
	panic("unexpected launch")
}
func (*tripwire) RecordOutcomeCAS(context.Context, entity.Fence, entity.OutcomeEvidence) error {
	panic("unexpected outcome write")
}
func (*tripwire) RecoverPrimary(context.Context, entity.Fence) (entity.AttemptState, error) {
	panic("unexpected recovery")
}
func (*tripwire) ScheduleKnownSafeRetry(context.Context, entity.Fence, time.Time) error {
	panic("unexpected retry")
}
func (*tripwire) CommitAuthorized(context.Context, entity.ReminderBinding, entity.Grant, time.Time) (entity.OutcomeEvidence, error) {
	panic("unexpected in-app execution")
}
func (*tripwire) SendBounded(context.Context, entity.Fence, outbound.TransientMessage) (outbound.MailOutcome, error) {
	panic("unexpected mail execution")
}
func (*tripwire) Admit(context.Context, time.Time) (time.Duration, error) {
	panic("unexpected deadline admission")
}

var (
	_ outbound.InboxStore      = (*tripwire)(nil)
	_ outbound.RevisionReader  = (*tripwire)(nil)
	_ outbound.DeliveryStore   = (*tripwire)(nil)
	_ outbound.InAppExecutor   = (*tripwire)(nil)
	_ outbound.MailTransport   = (*tripwire)(nil)
	_ outbound.DeadlineBarrier = (*tripwire)(nil)
)

func bound() integration.Bindings {
	p := new(tripwire)
	rpc := &testkit.RPC{Err: domain.ErrUnavailable}
	return integration.Bindings{
		Inbox: p, Revisions: p, Effects: testkit.NewTransactions(),
		Counts: rpc, Directory: rpc, Recipients: rpc, Authority: rpc,
		Deliveries: p, InApp: p, Mail: p, Barrier: p,
		Clock: testkit.NewClock(time.Unix(200, 0)), Revocations: new(testkit.Revocations),
	}
}

func TestBindingValidationIsInertAndDoesNotClaimServerReadiness(t *testing.T) {
	b := bound()
	if err := b.Validate(); err != nil {
		t.Fatal(err)
	}
	// Binding succeeds with the actual deterministic unavailable-server double.
	// Consumers must retain the error; an empty value is not an empty snapshot,
	// an eligible recipient, or reminder authorization.
	ctx := context.Background()
	if _, err := b.Counts.Snapshot(ctx, uuid.Nil, time.Time{}); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("counts unavailable: %v", err)
	}
	if _, err := b.Directory.ListSnapshot(ctx, uuid.Nil, uuid.Nil, time.Time{}, ""); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("directory unavailable: %v", err)
	}
	if _, err := b.Recipients.ResolveCurrent(ctx, uuid.Nil); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("recipient unavailable: %v", err)
	}
	if _, err := b.Authority.Authorize(ctx, entity.ReminderBinding{}); !errors.Is(err, domain.ErrUnavailable) {
		t.Fatalf("authority unavailable: %v", err)
	}
	if facts, effects, dispositions := b.Effects.(*testkit.MemoryTransactions).Counts(); facts+effects+dispositions != 0 {
		t.Fatal("validation created durable effects")
	}
}

func TestMissingBindingsFailClosedWithoutCallingOtherDependencies(t *testing.T) {
	for name, remove := range map[string]func(*integration.Bindings){
		"inbox":       func(b *integration.Bindings) { b.Inbox = nil },
		"revisions":   func(b *integration.Bindings) { b.Revisions = nil },
		"effects":     func(b *integration.Bindings) { b.Effects = nil },
		"counts":      func(b *integration.Bindings) { b.Counts = nil },
		"directory":   func(b *integration.Bindings) { b.Directory = nil },
		"recipients":  func(b *integration.Bindings) { b.Recipients = nil },
		"authority":   func(b *integration.Bindings) { b.Authority = nil },
		"deliveries":  func(b *integration.Bindings) { b.Deliveries = nil },
		"in_app":      func(b *integration.Bindings) { b.InApp = nil },
		"mail":        func(b *integration.Bindings) { b.Mail = nil },
		"barrier":     func(b *integration.Bindings) { b.Barrier = nil },
		"clock":       func(b *integration.Bindings) { b.Clock = nil },
		"revocations": func(b *integration.Bindings) { b.Revocations = nil },
	} {
		t.Run(name, func(t *testing.T) {
			b := bound()
			remove(&b)
			if err := b.Validate(); !errors.Is(err, domain.ErrUnavailable) {
				t.Fatalf("missing binding: %v", err)
			}
		})
	}
}

func TestTypedNilBindingsFailClosed(t *testing.T) {
	for name, remove := range map[string]func(*integration.Bindings){
		"inbox":       func(b *integration.Bindings) { b.Inbox = (*tripwire)(nil) },
		"revisions":   func(b *integration.Bindings) { b.Revisions = (*tripwire)(nil) },
		"effects":     func(b *integration.Bindings) { b.Effects = (*testkit.MemoryTransactions)(nil) },
		"counts":      func(b *integration.Bindings) { b.Counts = (*testkit.RPC)(nil) },
		"directory":   func(b *integration.Bindings) { b.Directory = (*testkit.RPC)(nil) },
		"recipients":  func(b *integration.Bindings) { b.Recipients = (*testkit.RPC)(nil) },
		"authority":   func(b *integration.Bindings) { b.Authority = (*testkit.RPC)(nil) },
		"deliveries":  func(b *integration.Bindings) { b.Deliveries = (*tripwire)(nil) },
		"in_app":      func(b *integration.Bindings) { b.InApp = (*tripwire)(nil) },
		"mail":        func(b *integration.Bindings) { b.Mail = (*tripwire)(nil) },
		"barrier":     func(b *integration.Bindings) { b.Barrier = (*tripwire)(nil) },
		"clock":       func(b *integration.Bindings) { b.Clock = (*testkit.Clock)(nil) },
		"revocations": func(b *integration.Bindings) { b.Revocations = (*testkit.Revocations)(nil) },
	} {
		t.Run(name, func(t *testing.T) {
			b := bound()
			remove(&b)
			if err := b.Validate(); !errors.Is(err, domain.ErrUnavailable) {
				t.Fatalf("typed nil binding: %v", err)
			}
		})
	}
}
