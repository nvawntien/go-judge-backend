package domain

import "time"

type Channel string

const (
	Email Channel = "email"
	InApp Channel = "in_app"
)

type Binding struct {
	ContestID            string
	Revision             int64
	StartsAt             time.Time
	UserID               string
	ReminderID           string
	DeliveryID           string
	Channel              Channel
	AttemptID            string
	WorkerFence          string
	PredecessorAttemptID string
}

type DecisionClass string

const (
	Unknown          DecisionClass = "unknown"
	Granted          DecisionClass = "granted"
	DeniedIneligible DecisionClass = "denied_ineligible"
	DeferredNoGrant  DecisionClass = "deferred_no_grant"
	ClosedNoGrant    DecisionClass = "closed_no_grant"
)

type Reason string

const (
	ObsoleteRevision       Reason = "obsolete_revision"
	ContestStarted         Reason = "contest_started"
	RegistrationIneligible Reason = "registration_ineligible"
	EligibilityUncertain   Reason = "eligibility_uncertain"
	ScheduleUnconfirmed    Reason = "schedule_unconfirmed"
	PredecessorUnresolved  Reason = "predecessor_unresolved"
	TriggerPending         Reason = "trigger_pending"
	RetryBlocked           Reason = "retry_blocked"
	ExplicitSeal           Reason = "explicit_seal"
)

type Grant struct {
	ID           string
	AuthorizedAt time.Time
	NotAfter     time.Time
}

type Decision struct {
	Class      DecisionClass
	Reason     Reason
	Revision   int64
	ObservedAt time.Time
	RetryAfter time.Duration
	Grant      *Grant
}

type OutcomeKind string

const (
	NotStarted           OutcomeKind = "not_started"
	TransientNotAccepted OutcomeKind = "transient_not_accepted"
	PermanentNotAccepted OutcomeKind = "permanent_not_accepted"
	RelayAccepted        OutcomeKind = "relay_accepted"
	Indeterminate        OutcomeKind = "indeterminate"
	EffectCommitted      OutcomeKind = "effect_committed"
	EffectNotCommitted   OutcomeKind = "effect_not_committed"
)

type OutcomeReport struct {
	AuthorizationID string
	Kind            OutcomeKind
	EvidenceID      string
	RecordedAt      time.Time
}

type Outcome struct {
	Report      OutcomeReport
	Revision    int64
	CommittedAt time.Time
}

type Attempt struct {
	Binding  Binding
	Decision Decision
	Outcome  *Outcome
}

type Slot struct {
	DeliveryID           string
	LastGrantedAttemptID string
}

type ResolveMode string

const (
	Observe     ResolveMode = "observe"
	SealNoGrant ResolveMode = "seal_no_grant"
)
