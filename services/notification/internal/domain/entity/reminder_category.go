package entity

const (
	EligibilityUncertain DecisionCategory = "eligibility_uncertain"
	TriggerPending       DecisionCategory = "trigger_pending"
	RetryBlocked         DecisionCategory = "retry_blocked"
)

// IsDeferred reports whether this advisory category belongs to a deferred no-grant decision.
func (c DecisionCategory) IsDeferred() bool {
	switch c {
	case ScheduleUnconfirmed, PredecessorUnresolved, EligibilityUncertain, TriggerPending, RetryBlocked:
		return true
	default:
		return false
	}
}
