package grpc

import (
	"time"

	"github.com/google/uuid"
	contestv1 "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/notification/internal/application/usecase/reminder"
	"go-judge-system/services/notification/internal/domain"
	"go-judge-system/services/notification/internal/domain/entity"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func encodeReminderBinding(binding entity.ReminderBinding) (*contestv1.ReminderBinding, error) {
	if err := reminder.ValidateBinding(binding); err != nil {
		return nil, err
	}
	channel := contestv1.ReminderChannel_REMINDER_CHANNEL_IN_APP
	if binding.Channel == entity.Email {
		channel = contestv1.ReminderChannel_REMINDER_CHANNEL_EMAIL
	}
	wire := &contestv1.ReminderBinding{
		ContestId: binding.ContestID.String(), ScheduleRevision: binding.ScheduleRevision, UserId: binding.RecipientID.String(),
		ReminderId: binding.ReminderID.String(), ReminderKind: contestv1.ReminderKind_REMINDER_KIND_THIRTY_MINUTE,
		DeliveryId: binding.Fence.DeliveryID.String(), AttemptId: binding.Fence.AttemptID.String(), Channel: channel,
		WorkerFence: &contestv1.WorkerFence{OwnerId: binding.Fence.OwnerID.String(), Generation: binding.Fence.Generation},
		StartsAt:    timestamppb.New(binding.StartsAt),
	}
	if binding.PredecessorID != uuid.Nil {
		id := binding.PredecessorID.String()
		wire.PredecessorAttemptId = &id
	}
	return wire, nil
}

func decodeReminderState(wire *contestv1.ReminderAttemptState, requested *contestv1.ReminderBinding, binding entity.ReminderBinding) (entity.AttemptState, error) {
	d := wire.GetDecision()
	if d == nil || !proto.Equal(d.Binding, requested) {
		return entity.AttemptState{}, domain.ErrConflict
	}
	decision := entity.ReminderDecision{
		Binding: binding, Revision: d.DecisionRevision, Decision: reminderDecisions[d.Decision],
		Category: reminderCategories[d.Category],
	}
	var err error
	if d.ObservedAt != nil {
		decision.ObservedAt, err = reminderTimestamp(d.ObservedAt)
		if err != nil {
			return entity.AttemptState{}, err
		}
	}
	if d.RetryAfter != nil {
		retry, err := reminderTimestamp(d.RetryAfter)
		if err != nil {
			return entity.AttemptState{}, err
		}
		decision.RetryAfter = &retry
	}
	if d.Grant != nil {
		grant, err := decodeReminderGrant(d.Grant)
		if err != nil {
			return entity.AttemptState{}, err
		}
		decision.Grant = &grant
	}
	state := entity.AttemptState{Decision: decision}
	if outcome := wire.GetOutcome(); outcome != nil {
		decoded, err := decodeReminderOutcome(outcome, requested, binding)
		if err != nil {
			return entity.AttemptState{}, err
		}
		state.Outcome = &decoded
	}
	return state, nil
}

func decodeReminderGrant(wire *contestv1.ReminderGrant) (entity.Grant, error) {
	id, idErr := reminderUUID(wire.AuthorizationId)
	authorized, authorizedErr := reminderTimestamp(wire.AuthorizedAt)
	starts, startErr := reminderTimestamp(wire.StartsAt)
	expires, expiresErr := reminderTimestamp(wire.NotAfter)
	if idErr != nil || authorizedErr != nil || startErr != nil || expiresErr != nil {
		return entity.Grant{}, domain.ErrConflict
	}
	return entity.Grant{ID: id, AuthorizedAt: authorized, StartsAt: starts, NotAfter: expires}, nil
}

func decodeReminderOutcome(wire *contestv1.ReminderOutcomeEvidence, requested *contestv1.ReminderBinding, binding entity.ReminderBinding) (entity.OutcomeEvidence, error) {
	id, idErr := reminderUUID(wire.EvidenceId)
	grant, grantErr := reminderUUID(wire.AuthorizationId)
	recorded, recordedErr := reminderTimestamp(wire.NotificationRecordedAt)
	committed, commitErr := reminderTimestamp(wire.CommittedAt)
	if idErr != nil || grantErr != nil || recordedErr != nil || commitErr != nil || !proto.Equal(wire.Binding, requested) {
		return entity.OutcomeEvidence{}, domain.ErrConflict
	}
	return entity.OutcomeEvidence{ID: id, Binding: binding, GrantID: grant, Outcome: reminderOutcomes[wire.Outcome],
		RecordedAt: recorded, ContestCommittedAt: committed, OutcomeRevision: wire.OutcomeRevision}, nil
}

func reminderUUID(value string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil || id.String() != value {
		return uuid.Nil, domain.ErrConflict
	}
	return id, nil
}

func reminderTimestamp(value *timestamppb.Timestamp) (time.Time, error) {
	if value.CheckValid() != nil || value.AsTime().IsZero() {
		return time.Time{}, domain.ErrConflict
	}
	return value.AsTime(), nil
}

var reminderDecisions = map[contestv1.ReminderDecisionClass]entity.DecisionClass{
	contestv1.ReminderDecisionClass_REMINDER_DECISION_GRANTED:           entity.DecisionGranted,
	contestv1.ReminderDecisionClass_REMINDER_DECISION_DENIED_INELIGIBLE: entity.DecisionDenied,
	contestv1.ReminderDecisionClass_REMINDER_DECISION_DEFERRED_NO_GRANT: entity.DecisionDeferred,
	contestv1.ReminderDecisionClass_REMINDER_DECISION_CLOSED_NO_GRANT:   entity.DecisionClosed,
	contestv1.ReminderDecisionClass_REMINDER_DECISION_UNKNOWN:           entity.DecisionUnknown,
}

var reminderCategories = map[contestv1.ReminderDecisionCategory]entity.DecisionCategory{
	contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_ELIGIBLE:                entity.Eligible,
	contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_OBSOLETE_REVISION:       entity.ObsoleteRevision,
	contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_START_REACHED:           entity.StartReached,
	contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_REGISTRATION_INELIGIBLE: entity.RegistrationIneligible,
	contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_SCHEDULE_UNCONFIRMED:    entity.ScheduleUnconfirmed,
	contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_PREDECESSOR_UNRESOLVED:  entity.PredecessorUnresolved,
	contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_SEALED:                  entity.Sealed,
	contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_RECOVERY_UNKNOWN:        entity.RecoveryUnknown,
	contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_ELIGIBILITY_UNCERTAIN:   entity.EligibilityUncertain,
	contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_TRIGGER_PENDING:         entity.TriggerPending,
	contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_RETRY_BLOCKED:           entity.RetryBlocked,
}

var reminderOutcomes = map[contestv1.ReminderOutcome]entity.Outcome{
	contestv1.ReminderOutcome_REMINDER_OUTCOME_NOT_STARTED:            entity.NotStarted,
	contestv1.ReminderOutcome_REMINDER_OUTCOME_TRANSIENT_NOT_ACCEPTED: entity.TransientNotAccepted,
	contestv1.ReminderOutcome_REMINDER_OUTCOME_PERMANENT_NOT_ACCEPTED: entity.PermanentNotAccepted,
	contestv1.ReminderOutcome_REMINDER_OUTCOME_RELAY_ACCEPTED:         entity.RelayAccepted,
	contestv1.ReminderOutcome_REMINDER_OUTCOME_INDETERMINATE:          entity.Indeterminate,
	contestv1.ReminderOutcome_REMINDER_OUTCOME_EFFECT_COMMITTED:       entity.EffectCommitted,
	contestv1.ReminderOutcome_REMINDER_OUTCOME_EFFECT_NOT_COMMITTED:   entity.EffectNotCommitted,
}

func contestOutcome(value entity.Outcome) contestv1.ReminderOutcome {
	for wire, outcome := range reminderOutcomes {
		if outcome == value {
			return wire
		}
	}
	return contestv1.ReminderOutcome_REMINDER_OUTCOME_UNSPECIFIED
}
