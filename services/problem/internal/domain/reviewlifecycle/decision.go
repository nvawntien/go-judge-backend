package reviewlifecycle

import (
	"go-judge-system/pkg/moderation"
	"time"
)

type Decision = moderation.Decision

// DecisionReceipt supplies the database time for the same-transaction event.
type DecisionReceipt struct {
	ID        string
	DecidedAt time.Time
}
