// Package outbound freezes Notification-owned application boundaries, not external protobuf wire definitions.
package outbound

import (
	"context"
	"github.com/google/uuid"
	"go-judge-system/services/notification/internal/domain/auth"
	"go-judge-system/services/notification/internal/domain/entity"
	"time"
)

type InboxStore interface {
	ListOwned(context.Context, auth.Actor, int, int) (entity.Snapshot, error)
	CountUnread(context.Context, auth.Actor) (entity.Snapshot, error)
	MarkReadOwned(context.Context, auth.Actor, uuid.UUID) (entity.ReadState, error)
}
type Clock = entity.Clock
type Revocations = auth.Revocations

// ApplyFactOnce commits receipt+all effects+transport disposition together, or rolls everything back.
// Effects are typed declarative values; there is no arbitrary callback permitting network work in the transaction.
type EffectUnitOfWork interface {
	ApplyFactOnce(context.Context, entity.Fact, []entity.Effect, entity.Disposition) (entity.CommitResult, error)
	RecordDisposition(context.Context, entity.Disposition) error
}
type RevisionReader interface {
	Snapshot(context.Context, auth.Actor) (entity.Snapshot, error)
}
type ReviewCountsReader interface {
	Snapshot(context.Context, uuid.UUID, time.Time) (entity.CountsSnapshot, error)
}
type DigestRecipientDirectory interface {
	ListSnapshot(context.Context, uuid.UUID, uuid.UUID, time.Time, string) (entity.RecipientPage, error)
}
type EmailRecipientResolver interface {
	ResolveCurrent(context.Context, uuid.UUID) (entity.EmailRecipient, error)
}
type ReminderAuthority interface {
	Authorize(context.Context, entity.ReminderBinding) (entity.AttemptState, error)
	Resolve(context.Context, entity.ReminderBinding, bool) (entity.AttemptState, error)
	RecordOutcome(context.Context, entity.OutcomeEvidence) (entity.AttemptState, error)
}
type DeliveryStore interface {
	Claim(context.Context, uuid.UUID, time.Time) (entity.Fence, error)
	RenewCAS(context.Context, entity.Fence, time.Time) error
	StoreDecisionCAS(context.Context, entity.Fence, entity.ReminderDecision) error
	BeginLaunchCAS(context.Context, entity.Fence, time.Time) error
	RecordOutcomeCAS(context.Context, entity.Fence, entity.OutcomeEvidence) error
	RecoverPrimary(context.Context, entity.Fence) (entity.AttemptState, error)
	ScheduleKnownSafeRetry(context.Context, entity.Fence, time.Time) error
}
type InAppExecutor interface {
	CommitAuthorized(context.Context, entity.ReminderBinding, entity.Grant, time.Time) (entity.OutcomeEvidence, error)
}

// Transport is implemented only by the separately approved SMTP extraction/delivery work.
type MailTransport interface {
	SendBounded(context.Context, entity.Fence, TransientMessage) (MailOutcome, error)
}
type TransientMessage struct{ To, Subject, Body string }
type MailOutcome struct {
	Outcome       entity.Outcome
	CleanupJoined bool
}
type DeadlineBarrier interface {
	Admit(context.Context, time.Time) (time.Duration, error)
}
