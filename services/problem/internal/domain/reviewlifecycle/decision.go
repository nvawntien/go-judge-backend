package reviewlifecycle

import (
	"strings"
	"time"
	"unicode/utf8"
)

// Decision keeps owning private text separate from publication intent. A
// persistence adapter must not copy Reason/Comment into a Notification fact.
type Decision struct {
	ID, Type, Category string
	Reason, Comment    *string
}

func (d Decision) Validate() error {
	if !canonicalUUID(d.ID) {
		return ErrInvalid
	}
	for _, s := range []*string{d.Reason, d.Comment} {
		if s != nil && (!utf8.ValidString(*s) || strings.ContainsRune(*s, 0)) {
			return ErrInvalid
		}
	}
	switch d.Type {
	case "approved":
		if d.Category != "" {
			return ErrInvalid
		}
	case "changes_requested":
		if d.Category != "" || d.Comment == nil || strings.TrimSpace(*d.Comment) == "" {
			return ErrInvalid
		}
	case "rejected":
		if d.Reason == nil || strings.TrimSpace(*d.Reason) == "" {
			return ErrInvalid
		}
		switch d.Category {
		case "broken", "quality", "duplicate", "policy", "other":
		default:
			return ErrInvalid
		}
	default:
		return ErrInvalid
	}
	return nil
}

// DecisionReceipt supplies the database time for the same-transaction event.
type DecisionReceipt struct {
	ID        string
	DecidedAt time.Time
}
