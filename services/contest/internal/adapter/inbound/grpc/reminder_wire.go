package grpc

import (
	"strconv"
	"strings"
	"time"

	contestv1 "go-judge-system/pkg/pb/contest/v1"
	"go-judge-system/services/contest/internal/application"
	"go-judge-system/services/contest/internal/domain"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// The opaque stored fence is lowercase canonical owner UUID, a colon, and
// positive canonical decimal int64 generation. UUIDs contain no colons and
// canonical decimal has one spelling per generation, so the pair round-trips.
func decodeBinding(w *contestv1.ReminderBinding) (domain.Binding, error) {
	if w == nil || w.ScheduleRevision <= 0 || w.ReminderKind != contestv1.ReminderKind_REMINDER_KIND_THIRTY_MINUTE ||
		!domain.IsCanonicalUUID(w.ContestId) || !domain.IsCanonicalUUID(w.UserId) ||
		!domain.IsCanonicalUUID(w.ReminderId) || !domain.IsCanonicalUUID(w.DeliveryId) || !domain.IsCanonicalUUID(w.AttemptId) {
		return domain.Binding{}, application.ErrInvalid
	}
	start, valid := decodeTimestamp(w.StartsAt)
	fence := w.WorkerFence
	if !valid || fence == nil || !domain.IsCanonicalUUID(fence.OwnerId) || fence.Generation <= 0 {
		return domain.Binding{}, application.ErrInvalid
	}
	if w.PredecessorAttemptId != nil &&
		(!domain.IsCanonicalUUID(*w.PredecessorAttemptId) || *w.PredecessorAttemptId == w.AttemptId) {
		return domain.Binding{}, application.ErrInvalid
	}
	var channel domain.Channel
	switch w.Channel {
	case contestv1.ReminderChannel_REMINDER_CHANNEL_IN_APP:
		channel = domain.InApp
	case contestv1.ReminderChannel_REMINDER_CHANNEL_EMAIL:
		channel = domain.Email
	default:
		return domain.Binding{}, application.ErrInvalid
	}
	return domain.Binding{
		ContestID: w.ContestId, Revision: w.ScheduleRevision, StartsAt: start, UserID: w.UserId,
		ReminderID: w.ReminderId, DeliveryID: w.DeliveryId, AttemptID: w.AttemptId, Channel: channel,
		WorkerFence: fence.OwnerId + ":" + strconv.FormatInt(fence.Generation, 10), PredecessorAttemptID: w.GetPredecessorAttemptId(),
	}, nil
}

func encodeBinding(b domain.Binding) (*contestv1.ReminderBinding, error) {
	owner, decimal, found := strings.Cut(b.WorkerFence, ":")
	generation, err := strconv.ParseInt(decimal, 10, 64)
	if !found || err != nil || strconv.FormatInt(generation, 10) != decimal {
		return nil, application.ErrUnavailable
	}
	var channel contestv1.ReminderChannel
	switch b.Channel {
	case domain.InApp:
		channel = contestv1.ReminderChannel_REMINDER_CHANNEL_IN_APP
	case domain.Email:
		channel = contestv1.ReminderChannel_REMINDER_CHANNEL_EMAIL
	}
	wire := &contestv1.ReminderBinding{
		ContestId: b.ContestID, ScheduleRevision: b.Revision, StartsAt: timestamppb.New(b.StartsAt), UserId: b.UserID,
		ReminderId: b.ReminderID, DeliveryId: b.DeliveryID, AttemptId: b.AttemptID, Channel: channel,
		ReminderKind: contestv1.ReminderKind_REMINDER_KIND_THIRTY_MINUTE,
		WorkerFence:  &contestv1.WorkerFence{OwnerId: owner, Generation: generation},
	}
	if b.PredecessorAttemptID != "" {
		wire.PredecessorAttemptId = &b.PredecessorAttemptID
	}
	if _, err := decodeBinding(wire); err != nil {
		return nil, application.ErrUnavailable
	}
	return wire, nil
}

func decodeTimestamp(value *timestamppb.Timestamp) (time.Time, bool) {
	if value == nil || value.CheckValid() != nil {
		return time.Time{}, false
	}
	t := value.AsTime()
	return t, !t.IsZero()
}

func encodeTimestamp(t time.Time) (*timestamppb.Timestamp, bool) {
	stamp := timestamppb.New(t)
	return stamp, !t.IsZero() && stamp.CheckValid() == nil
}

var outcomeKinds = map[contestv1.ReminderOutcome]domain.OutcomeKind{
	contestv1.ReminderOutcome_REMINDER_OUTCOME_NOT_STARTED:            domain.NotStarted,
	contestv1.ReminderOutcome_REMINDER_OUTCOME_TRANSIENT_NOT_ACCEPTED: domain.TransientNotAccepted,
	contestv1.ReminderOutcome_REMINDER_OUTCOME_PERMANENT_NOT_ACCEPTED: domain.PermanentNotAccepted,
	contestv1.ReminderOutcome_REMINDER_OUTCOME_RELAY_ACCEPTED:         domain.RelayAccepted,
	contestv1.ReminderOutcome_REMINDER_OUTCOME_INDETERMINATE:          domain.Indeterminate,
	contestv1.ReminderOutcome_REMINDER_OUTCOME_EFFECT_COMMITTED:       domain.EffectCommitted,
	contestv1.ReminderOutcome_REMINDER_OUTCOME_EFFECT_NOT_COMMITTED:   domain.EffectNotCommitted,
}

func allowedOutcome(channel domain.Channel, outcome domain.OutcomeKind) bool {
	switch outcome {
	case domain.NotStarted:
		return channel == domain.Email || channel == domain.InApp
	case domain.TransientNotAccepted, domain.PermanentNotAccepted, domain.RelayAccepted, domain.Indeterminate:
		return channel == domain.Email
	case domain.EffectCommitted, domain.EffectNotCommitted:
		return channel == domain.InApp
	default:
		return false
	}
}

func decodeOutcomeReport(req *contestv1.RecordReminderAttemptOutcomeRequest, channel domain.Channel) (domain.OutcomeReport, error) {
	at, valid := decodeTimestamp(req.GetRecordedAt())
	kind := outcomeKinds[req.GetOutcome()]
	if !valid || !allowedOutcome(channel, kind) ||
		!domain.IsCanonicalUUID(req.GetAuthorizationId()) || !domain.IsCanonicalUUID(req.GetEvidenceId()) {
		return domain.OutcomeReport{}, application.ErrInvalid
	}
	return domain.OutcomeReport{Kind: kind, AuthorizationID: req.GetAuthorizationId(), EvidenceID: req.GetEvidenceId(), RecordedAt: at}, nil
}

type assessment struct {
	class    contestv1.ReminderDecisionClass
	category contestv1.ReminderDecisionCategory
}

var noGrantAssessments = map[domain.Reason]assessment{
	domain.ObsoleteRevision:       {contestv1.ReminderDecisionClass_REMINDER_DECISION_DENIED_INELIGIBLE, contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_OBSOLETE_REVISION},
	domain.ContestStarted:         {contestv1.ReminderDecisionClass_REMINDER_DECISION_DENIED_INELIGIBLE, contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_START_REACHED},
	domain.RegistrationIneligible: {contestv1.ReminderDecisionClass_REMINDER_DECISION_DENIED_INELIGIBLE, contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_REGISTRATION_INELIGIBLE},
	domain.ScheduleUnconfirmed:    {contestv1.ReminderDecisionClass_REMINDER_DECISION_DEFERRED_NO_GRANT, contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_SCHEDULE_UNCONFIRMED},
	domain.PredecessorUnresolved:  {contestv1.ReminderDecisionClass_REMINDER_DECISION_DEFERRED_NO_GRANT, contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_PREDECESSOR_UNRESOLVED},
	domain.EligibilityUncertain:   {contestv1.ReminderDecisionClass_REMINDER_DECISION_DEFERRED_NO_GRANT, contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_ELIGIBILITY_UNCERTAIN},
	domain.TriggerPending:         {contestv1.ReminderDecisionClass_REMINDER_DECISION_DEFERRED_NO_GRANT, contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_TRIGGER_PENDING},
	domain.RetryBlocked:           {contestv1.ReminderDecisionClass_REMINDER_DECISION_DEFERRED_NO_GRANT, contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_RETRY_BLOCKED},
	domain.ExplicitSeal:           {contestv1.ReminderDecisionClass_REMINDER_DECISION_CLOSED_NO_GRANT, contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_SEALED},
}

func encodeAttempt(attempt domain.Attempt) (*contestv1.ReminderAttemptState, error) {
	binding, err := encodeBinding(attempt.Binding)
	if err != nil {
		return nil, err
	}
	d := attempt.Decision
	decision := &contestv1.ReminderDecision{Binding: binding}
	state := &contestv1.ReminderAttemptState{Decision: decision}
	if d.Class == domain.Unknown {
		if d.Reason != "" || d.Revision != 0 || !d.ObservedAt.IsZero() || d.RetryAfter != 0 || d.Grant != nil || attempt.Outcome != nil {
			return nil, application.ErrUnavailable
		}
		decision.Decision = contestv1.ReminderDecisionClass_REMINDER_DECISION_UNKNOWN
		decision.Category = contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_RECOVERY_UNKNOWN
		return state, nil
	}

	observed, valid := encodeTimestamp(d.ObservedAt)
	if !valid || d.Revision <= 0 {
		return nil, application.ErrUnavailable
	}
	decision.DecisionRevision, decision.ObservedAt = d.Revision, observed
	if d.Class == domain.Granted {
		grant, err := encodeGrant(d, attempt.Binding.StartsAt)
		if err != nil {
			return nil, err
		}
		decision.Decision = contestv1.ReminderDecisionClass_REMINDER_DECISION_GRANTED
		decision.Category = contestv1.ReminderDecisionCategory_REMINDER_CATEGORY_ELIGIBLE
		decision.Grant = grant
		if attempt.Outcome != nil {
			state.Outcome, err = encodeOutcome(*attempt.Outcome, binding, attempt.Binding.Channel, grant.AuthorizationId)
		}
		return state, err
	}

	mapped, ok := noGrantAssessments[d.Reason]
	if !ok || d.Grant != nil || attempt.Outcome != nil || !matchingNoGrantClass(d.Class, mapped.class) {
		return nil, application.ErrUnavailable
	}
	decision.Decision, decision.Category = mapped.class, mapped.category
	if d.Class == domain.DeferredNoGrant && d.RetryAfter > 0 {
		retry := d.ObservedAt.Add(d.RetryAfter)
		if retry.After(d.ObservedAt) && retry.Before(attempt.Binding.StartsAt) {
			decision.RetryAfter = timestamppb.New(retry)
		}
	}
	return state, nil
}

func matchingNoGrantClass(class domain.DecisionClass, wire contestv1.ReminderDecisionClass) bool {
	switch class {
	case domain.DeniedIneligible:
		return wire == contestv1.ReminderDecisionClass_REMINDER_DECISION_DENIED_INELIGIBLE
	case domain.DeferredNoGrant:
		return wire == contestv1.ReminderDecisionClass_REMINDER_DECISION_DEFERRED_NO_GRANT
	case domain.ClosedNoGrant:
		return wire == contestv1.ReminderDecisionClass_REMINDER_DECISION_CLOSED_NO_GRANT
	default:
		return false
	}
}

func encodeGrant(decision domain.Decision, start time.Time) (*contestv1.ReminderGrant, error) {
	grant := decision.Grant
	if grant == nil || decision.Reason != "" || !domain.IsCanonicalUUID(grant.ID) || !grant.AuthorizedAt.Equal(decision.ObservedAt) ||
		!grant.AuthorizedAt.Before(start) || grant.AuthorizedAt.Before(start.Add(-30*time.Minute)) {
		return nil, application.ErrUnavailable
	}
	// Check the authority's stored cutoff and serialize it verbatim.
	maximum := grant.AuthorizedAt.Add(30 * time.Second)
	if start.Before(maximum) {
		maximum = start
	}
	if !grant.NotAfter.Equal(maximum) {
		return nil, application.ErrUnavailable
	}
	return &contestv1.ReminderGrant{
		AuthorizationId: grant.ID, AuthorizedAt: timestamppb.New(grant.AuthorizedAt),
		StartsAt: timestamppb.New(start), NotAfter: timestamppb.New(grant.NotAfter),
	}, nil
}

func encodeOutcome(outcome domain.Outcome, binding *contestv1.ReminderBinding, channel domain.Channel, grantID string) (*contestv1.ReminderOutcomeEvidence, error) {
	report := outcome.Report
	recorded, recordedOK := encodeTimestamp(report.RecordedAt)
	committed, committedOK := encodeTimestamp(outcome.CommittedAt)
	if !recordedOK || !committedOK || outcome.Revision <= 0 || report.AuthorizationID != grantID ||
		!domain.IsCanonicalUUID(report.EvidenceID) || !allowedOutcome(channel, report.Kind) {
		return nil, application.ErrUnavailable
	}
	for wire, kind := range outcomeKinds {
		if kind == report.Kind {
			return &contestv1.ReminderOutcomeEvidence{
				Binding: binding, AuthorizationId: report.AuthorizationID, Outcome: wire, EvidenceId: report.EvidenceID,
				NotificationRecordedAt: recorded, CommittedAt: committed, OutcomeRevision: outcome.Revision,
			}, nil
		}
	}
	return nil, application.ErrUnavailable
}
