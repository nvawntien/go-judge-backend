// Package entity contains Notification-owned values; never external database models or arbitrary content.
package entity

import (
	"github.com/google/uuid"

	"time"
)

type Kind string

const (
	DiscussionApproved         Kind = "discussion_approved"
	DiscussionChangesRequested Kind = "discussion_changes_requested"
	DiscussionRejected         Kind = "discussion_rejected"
	DiscussionPublished        Kind = "discussion_published"
	DiscussionLiked            Kind = "discussion_liked"
	DiscussionCommented        Kind = "discussion_commented"
	DiscussionReplied          Kind = "discussion_replied"
	DesignGraded               Kind = "design_graded"
	UserFollowed               Kind = "user_followed"
	PremiumGranted             Kind = "premium_granted"
	PremiumExpiring            Kind = "premium_expiring"
	PremiumExpired             Kind = "premium_expired"
	PrecheckFailed             Kind = "precheck_failed"
	ModerationApproved         Kind = "moderation_approved"
	ModerationChangesRequested Kind = "moderation_changes_requested"
	ModerationRejected         Kind = "moderation_rejected"
	ModeratorDigest            Kind = "moderator_digest"
	ContestStartingSoon        Kind = "contest_starting_soon"
)

type Reference struct {
	ContentKind, Subject, ReasonCategory string
	ReviewID, DecisionID, ContestID      uuid.UUID
	ScheduleRevision                     int64
	StartsAt                             time.Time
	BatchDate                            string
	ProblemCount, QuizCount              int64
}
type Item struct {
	ID, RecipientID       uuid.UUID
	Kind                  Kind
	Reference             Reference
	OccurredAt, CreatedAt time.Time
	ReadAt                *time.Time
}
type Snapshot struct {
	Items                       []Item
	Page, Limit                 int
	Total, UnreadCount, Version int64
}
type ReadState struct {
	ID                   uuid.UUID
	ReadAt               time.Time
	UnreadCount, Version int64
}
type Fact struct {
	CorrelationID *uuid.UUID // present only for canonical known producer provenance; never inferred from transport
	Source        string
	ID            uuid.UUID
	Type, Subject string
	Digest        [32]byte
	OccurredAt    time.Time
}
type Effect struct {
	PremiumMail           PremiumMail
	RecipientID, TargetID uuid.UUID
	Channel               string
	Kind                  Kind
	Reference             Reference
	LogicalKey            string
}
type Position struct {
	Topic     string
	Partition int32
	Offset    int64
}
type Disposition struct {
	Position Position
	Digest   [32]byte
	Category string
	SeenAt   time.Time
}
type CommitResult struct {
	Existing bool
	TargetID uuid.UUID
}
type Fence struct {
	DeliveryID, AttemptID, OwnerID uuid.UUID
	Generation                     int64
}
type Channel string

const (
	InApp Channel = "in_app"
	Email Channel = "email"
)

type ReminderKind string

const ThirtyMinute ReminderKind = "starting_soon_30m"

type DecisionClass string

const (
	DecisionGranted  DecisionClass = "granted"
	DecisionDenied   DecisionClass = "denied_ineligible"
	DecisionDeferred DecisionClass = "deferred_no_grant"
	DecisionClosed   DecisionClass = "closed_no_grant"
	DecisionUnknown  DecisionClass = "unknown"
)

type DecisionCategory string

const (
	Eligible               DecisionCategory = "eligible"
	ObsoleteRevision       DecisionCategory = "obsolete_revision"
	StartReached           DecisionCategory = "start_reached"
	RegistrationIneligible DecisionCategory = "registration_ineligible"
	ScheduleUnconfirmed    DecisionCategory = "schedule_unconfirmed"
	PredecessorUnresolved  DecisionCategory = "predecessor_unresolved"
	Sealed                 DecisionCategory = "sealed"
	RecoveryUnknown        DecisionCategory = "recovery_unknown"
)

type Outcome string

const (
	NotStarted           Outcome = "not_started"
	TransientNotAccepted Outcome = "transient_not_accepted"
	PermanentNotAccepted Outcome = "permanent_not_accepted"
	RelayAccepted        Outcome = "relay_accepted"
	Indeterminate        Outcome = "indeterminate"
	EffectCommitted      Outcome = "effect_committed"
	EffectNotCommitted   Outcome = "effect_not_committed"
)

func (o Outcome) ValidFor(c Channel) bool {
	if o == NotStarted {
		return c == Email || c == InApp
	}
	if c == Email {
		return o == TransientNotAccepted || o == PermanentNotAccepted || o == RelayAccepted || o == Indeterminate
	}
	return c == InApp && (o == EffectCommitted || o == EffectNotCommitted)
}

type ReminderBinding struct {
	Fence                                             Fence
	ReminderID, ContestID, RecipientID, PredecessorID uuid.UUID
	ScheduleRevision                                  int64
	Channel                                           Channel
	Kind                                              ReminderKind
	StartsAt                                          time.Time
}
type Grant struct {
	ID                               uuid.UUID
	AuthorizedAt, StartsAt, NotAfter time.Time
}
type ReminderDecision struct {
	Decision   DecisionClass
	RetryAfter *time.Time
	Binding    ReminderBinding
	Revision   int64
	Category   DecisionCategory
	ObservedAt time.Time
	Grant      *Grant
}
type OutcomeEvidence struct {
	ID                             uuid.UUID
	Binding                        ReminderBinding
	GrantID                        uuid.UUID
	Outcome                        Outcome
	RecordedAt, ContestCommittedAt time.Time
	OutcomeRevision                int64
}
type AttemptState struct {
	Decision ReminderDecision
	Outcome  *OutcomeEvidence
}
type CountsSnapshot struct {
	ID, RequestID     uuid.UUID
	DueAt, ExpiresAt  time.Time
	Problems, Quizzes int64
}
type RecipientPage struct {
	SnapshotID, RequestID uuid.UUID
	DueAt, ExpiresAt      time.Time
	Recipients            []uuid.UUID
	NextToken             string
	Complete              bool
}

// Address is transient memory only. Never embed in a persistence entity, log or trace.
type EmailRecipient struct {
	Eligible bool
	Address  string
}
type Clock interface{ Now() time.Time }
