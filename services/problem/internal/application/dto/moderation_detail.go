package dto

// ModerationDetail is the exact minimized historical-detail response. Reasons
// and comments remain plain text and must never be copied to Notification events.
type ModerationDetail struct {
	ReviewID       string  `json:"review_id"`
	DecisionID     string  `json:"decision_id"`
	ContentKind    string  `json:"content_kind"`
	Subject        string  `json:"subject"`
	Decision       string  `json:"decision"`
	ReasonCategory string  `json:"reason_category,omitempty"`
	Reason         *string `json:"reason"`
	Comment        *string `json:"comment"`
	DecidedAt      string  `json:"decided_at"`
}
